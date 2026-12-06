// Package nodeconfig publishes configuration for nodes and shared traffic services.
// Topology builders populate typed data directly; no intermediate text files are read.
package nodeconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const FileName = "node_config.json"

type Endpoint struct {
	ChainMakerP2PPort int    `json:"chainmaker_p2p_port,omitempty"`
	ControlPort       int    `json:"control_port,omitempty"`
	Name              string `json:"name"`
	GraphNodeID       int    `json:"graph_node_id"`
	IPv4              string `json:"ipv4"`
	IPv6              string `json:"ipv6"`
	IPv6Service       string `json:"ipv6_service,omitempty"`
}

// PlainIPv6Service is independent of link lifetimes and SRv6 locators/services.
func PlainIPv6Service(nodeType, id int) string {
	return fmt.Sprintf("fd00:5ea:%x:%x::1", nodeType, id)
}

// SRv6Service identifies an endpoint independently of its physical interfaces.
// Static topologies and controller-managed constellations use the same scheme.
func SRv6Service(nodeType, id int) string {
	return fmt.Sprintf("fd00:5e7:%x:%x::1", nodeType, id)
}

type Interface struct {
	EdgeID       string     `json:"edge_id,omitempty"`
	EdgeFault    *EdgeFault `json:"edge_fault,omitempty"`
	Name         string     `json:"name"`
	LinkID       int        `json:"link_id"`
	SourceNodeID int        `json:"source_node_id"`
	TargetNodeID int        `json:"target_node_id"`
	PeerIPv4     string     `json:"peer_ipv4"`
}

// EdgeFault 作用于本接口出方向的 SEC_PATH_MAB 数据包，概率单位为百万分之一。
type EdgeFault struct {
	DropPPM    int `json:"drop_ppm"`
	CorruptPPM int `json:"corrupt_ppm"`
}

func (f *EdgeFault) Validate() error {
	if f != nil && (f.DropPPM < 0 || f.DropPPM > 1000000 || f.CorruptPPM < 0 || f.CorruptPPM > 1000000) {
		return fmt.Errorf("edge fault probabilities must be integers in 0..1000000 ppm")
	}
	return nil
}

type Route struct {
	Source      int   `json:"source"`
	Destination int   `json:"destination"`
	LinkIDs     []int `json:"link_ids"`
	NodeIDs     []int `json:"node_ids"`
}

type Config struct {
	SchemaVersion  int                `json:"schema_version"`
	NetworkStartup *NetworkStartup    `json:"network_startup,omitempty"`
	Node           map[string]string  `json:"node"`
	Interfaces     []Interface        `json:"interfaces"`
	Endpoints      []Endpoint         `json:"endpoints"`
	Routing        map[string][]Route `json:"routing"`
	Multipath      map[string][][]int `json:"multipath"`
	Learning       Learning           `json:"learning"`
	SRv6           SRv6               `json:"srv6"`
}

type Learning struct {
	Interfaces []Interface                `json:"interfaces"`
	Topology   json.RawMessage            `json:"topology"`
	Peers      map[string]json.RawMessage `json:"peers,omitempty"`
}

type SRv6Route struct {
	Destination string   `json:"destination"`
	Segments    []string `json:"segments"`
	Interface   string   `json:"interface"`
}
type SRv6Destination struct {
	IPv6      string `json:"ipv6"`
	Interface string `json:"interface"`
}
type SRv6 struct {
	Mode           string                     `json:"mode,omitempty"`
	Locator        string                     `json:"locator,omitempty"`
	NodeAddress    string                     `json:"node_address,omitempty"`
	ServiceAddress string                     `json:"service_address,omitempty"`
	LocalSID       string                     `json:"local_sid,omitempty"`
	Routes         []SRv6Route                `json:"routes"`
	Destinations   map[string]SRv6Destination `json:"destinations"`
	PathLengths    map[string]int             `json:"path_lengths"`
}

func New() *Config {
	cfg := &Config{SchemaVersion: 2, Node: map[string]string{}, Interfaces: []Interface{}, Endpoints: []Endpoint{},
		Routing:  map[string][]Route{"unicast": {}, "multicast": {}, "multipath": {}},
		Learning: Learning{Interfaces: []Interface{}},
		SRv6:     SRv6{Mode: "static", Routes: []SRv6Route{}, Destinations: map[string]SRv6Destination{}, PathLengths: map[string]int{}},
	}
	cfg.ResetMultipath()
	return cfg
}

func (cfg *Config) ResetMultipath() {
	cfg.Routing["multipath"] = []Route{}
	cfg.Multipath = map[string][][]int{"path_count": {}, "relationships": {}, "output_links": {}, "source_segments": {}, "intermediate_segments": {}}
}

func Write(nodeDir string, cfg *Config) error {
	if cfg == nil || cfg.SchemaVersion != 2 || cfg.Node["container_name"] == "" {
		return fmt.Errorf("node configuration has not been prepared for %s", nodeDir)
	}
	if err := os.MkdirAll(nodeDir, 0755); err != nil {
		return err
	}
	return writeAtomic(nodeDir, cfg)
}

func writeAtomic(nodeDir string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(nodeDir, ".node-config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Chmod(f.Name(), 0644); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(nodeDir, FileName))
}
