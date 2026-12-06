package sec_path_mab_topology

import (
	"fmt"
	"github.com/spf13/cobra"
	"zhanghefan123/security_topology/cmd/tools"
	"zhanghefan123/security_topology/cmd/variables"
	"zhanghefan123/security_topology/modules/entities/real_entities/online/topology"
	"zhanghefan123/security_topology/modules/logger"
)

var (
	candidateEdges        = 2
	secPathTopologyLogger = logger.GetLogger(logger.ModuleMainCmdSecPathTopology)
)

// CreateSecPathMabTopologyCommand 使用方式 ./cmd sec_path_mab -s 3 -lr 50000 -hr 250000
func CreateSecPathMabTopologyCommand() *cobra.Command {
	var secPathMabTopologyCommand = &cobra.Command{
		Use:   "sec_path_mab",
		Short: "sec_path_mab",
		Long:  "sec_path_mab",
		RunE:  func(cmd *cobra.Command, args []string) error { return core() },
	}
	tools.AttachFlags(secPathMabTopologyCommand, []string{tools.FlagNameOfSecPathMabHops,
		tools.FlagNameOfLowRatio, tools.FlagNameOfHighRatio})
	secPathMabTopologyCommand.Flags().IntVarP(&candidateEdges, "candidate-edges", "k", 2, "每段候选边数，1 表示单链")
	return secPathMabTopologyCommand
}

// core sec_path_mab
func core() error {
	hops := variables.UserSelectedNumberOfHops
	low, high := variables.UserSelectedLowRatio, variables.UserSelectedHighRatio
	if hops < 1 || candidateEdges < 1 || hops > 127/candidateEdges || low < 0 || low > 1000000 || high < 0 || high > 1000000 {
		return fmt.Errorf("invalid hops, candidates or ppm")
	}
	paths := 1
	for i := 0; i < hops; i++ {
		if paths > 1124/candidateEdges {
			return fmt.Errorf("more than 1124 paths")
		}
		paths *= candidateEdges
	}
	return topology.MarshalTopologyDescription(topology.GenerateTopologyDescription(hops, candidateEdges, low, high))
}
