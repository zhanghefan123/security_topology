package startup

import (
	"fmt"
	"time"

	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/services/http_server/params/blockchain"
	"zhanghefan123/security_topology/services/http_server/params/network"
)

// ProcessStartTopologyParams applies the derived values that cannot be sent by
// chain_simulation, such as absolute paths, local addresses, and parsed times.
func ProcessStartTopologyParams(startTopologyParams *StartTopologyParams) error {
	if startTopologyParams == nil {
		return fmt.Errorf("start topology params must not be nil")
	}
	writeOptions, err := startTopologyParams.ServicesConfig.EtcdConfig.WriteBatch.Normalized()
	if err != nil {
		return err
	}
	startTopologyParams.ServicesConfig.EtcdConfig.WriteBatch = writeOptions
	concurrency, err := startTopologyParams.ServicesConfig.ContainerStart.ConcurrencyLimit()
	if err != nil {
		return err
	}
	startTopologyParams.ServicesConfig.ContainerStart.Concurrency = concurrency
	linkSetup, err := startTopologyParams.ServicesConfig.LinkSetup.Normalized()
	if err != nil {
		return err
	}
	startTopologyParams.ServicesConfig.LinkSetup = linkSetup
	cleanup, err := startTopologyParams.ServicesConfig.Cleanup.Normalized()
	if err != nil {
		return err
	}
	startTopologyParams.ServicesConfig.Cleanup = cleanup
	if err := resolveTopologyProtocols(startTopologyParams); err != nil {
		return err
	}
	for _, node := range startTopologyParams.TopologyParams.Nodes {
		if err := node.ValidateRouterOptions(); err != nil {
			return err
		}
	}
	if err := deriveMabTopology(startTopologyParams); err != nil {
		return err
	}
	if startTopologyParams.NetworkConfig.SRv6RoutingMode == "" {
		startTopologyParams.NetworkConfig.SRv6RoutingMode = network.SRv6Static
	}
	networkConfig := startTopologyParams.NetworkConfig
	if networkConfig.EnableSRv6 {
		switch networkConfig.SRv6RoutingMode {
		case network.SRv6Static:
		case network.SRv6Controller:
			// FRR may independently maintain ordinary IP reachability. OSPFv3
			// exports a separate service prefix, never the SRv6 service /128s.
		default:
			return fmt.Errorf("unsupported srv6_routing_mode: %s", networkConfig.SRv6RoutingMode)
		}
	}

	// constellation modification
	startTopologyParams.ConstellationConfig.SatelliteConfig.Type = int32(types.NormalizeNodeType(
		types.NetworkNodeType(startTopologyParams.ConstellationConfig.SatelliteConfig.Type)))
	if err := startTopologyParams.ConstellationConfig.PolarISL.Normalize(); err != nil {
		return err
	}
	goStartTime, err := resolveStartTime(startTopologyParams.ConstellationConfig.StartTime)
	if err != nil {
		return err
	}
	startTopologyParams.ConstellationConfig.GoStartTime = goStartTime
	startTopologyParams.ConstellationConfig.ISLBandwidth *= 1e6
	startTopologyParams.ConstellationConfig.GSLBandwidth *= 1e6

	// resolve blockchain type
	startTopologyParams.BlockChainParams.BasicBlockChainParmas.BlockchainType = blockchain.ResolveBlockChainType(
		startTopologyParams.BlockChainParams.BasicBlockChainParmas.BlockchainTypeStr,
	)

	// get validate ospf version
	if startTopologyParams.NetworkConfig.EnableFrr || !startTopologyParams.NetworkConfig.UsesControllerSRv6() {
		if err = validateOspfVersion(startTopologyParams.NetworkConfig.OspfVersion); err != nil {
			return err
		}
	}
	return nil
}

func resolveStartTime(value string) (time.Time, error) {
	result, err := time.ParseInLocation("2006|1|2|15|4|5", value, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse constellation start time %q: %w", value, err)
	}
	return result, nil
}

func validateOspfVersion(version string) error {
	var availableOspfVersions = map[string]struct{}{
		"ospfv2": {},
		"ospfv3": {},
		"dual":   {},
	}
	if _, ok := availableOspfVersions[version]; !ok {
		return fmt.Errorf("unsupported OSPF version: %s", version)
	}
	return nil
}
