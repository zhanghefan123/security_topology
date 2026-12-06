package topology

import (
	"encoding/json"
	"fmt"

	"zhanghefan123/security_topology/modules/entities/real_entities/online/params"
	"zhanghefan123/security_topology/modules/nodeconfig"
	fsutil "zhanghefan123/security_topology/utils/fs"
)

type Description struct {
	NumberOfHops     int                     `json:"number_of_hops"`
	CandidatesPerHop int                     `json:"candidate_edges_per_hop"`
	SourceDestParams params.SourceDestParams `json:"source_dest_params"`
	Nodes            []params.SimNodeParam   `json:"nodes"`
	Edges            []params.SimLinkParam   `json:"edges"`
}

// 每段候选数为 1 时生成单链，无需另一种拓扑模式。
func GenerateTopologyDescription(hops, candidates, low, high int) *Description {
	d := &Description{NumberOfHops: hops, CandidatesPerHop: candidates,
		SourceDestParams: params.SourceDestParams{Source: "EndHost-1", Destination: fmt.Sprintf("EndHost-%d", hops+1)}}
	for i := 0; i <= hops; i++ {
		role := "PathValidationRouter"
		if i == 0 || i == hops {
			role = "EndHost"
		}
		d.Nodes = append(d.Nodes, params.SimNodeParam{Index: i + 1, Type: role})
	}
	for h := 0; h < hops; h++ {
		for k := 0; k < candidates; k++ {
			rate := low
			if k%2 == 1 {
				rate = high
			}
			d.Edges = append(d.Edges, params.SimLinkParam{
				EdgeID: fmt.Sprintf("mab-%d-%d", h+1, k+1), SourceNode: d.Nodes[h], TargetNode: d.Nodes[h+1], Fault: &nodeconfig.EdgeFault{CorruptPPM: rate}})
		}
	}
	return d
}

func MarshalTopologyDescription(d *Description) error {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteStringIntoFile(fmt.Sprintf("./topology_with_%d_hops.json", d.NumberOfHops), string(data))
}
