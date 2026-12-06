package topology

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/link"
	"zhanghefan123/security_topology/modules/entities/real_entities/atlas/entities"
	"zhanghefan123/security_topology/modules/entities/real_entities/atlas/generate"
	"zhanghefan123/security_topology/modules/entities/real_entities/nodes"
	"zhanghefan123/security_topology/modules/nodeconfig"
	textutil "zhanghefan123/security_topology/utils/text"
)

func (t *Topology) nodeConfiguration(name string) (*nodeconfig.Config, error) {
	abstract, ok := t.AbstractNodesMap[t.resolvePathNodeName(name)]
	if !ok {
		return nil, fmt.Errorf("unknown configuration node %s", name)
	}
	n, err := abstract.GetNormalNodeFromAbstractNode()
	if err != nil {
		return nil, err
	}
	return n.Config, nil
}

// Exact identities win in mixed topologies. Old path files may still name
// LirNode-N when used with a new Router-N path-validation topology, and vice versa.
func (t *Topology) resolvePathNodeName(name string) string {
	if _, exists := t.AbstractNodesMap[name]; exists {
		return name
	}
	alias := ""
	if strings.HasPrefix(name, "LirNode-") {
		alias = "Router-" + strings.TrimPrefix(name, "LirNode-")
	} else if strings.HasPrefix(name, "Router-") {
		alias = "LirNode-" + strings.TrimPrefix(name, "Router-")
	}
	if abstract := t.AbstractNodesMap[alias]; abstract != nil {
		if router, ok := abstract.ActualNode.(*nodes.Router); ok && router.Config != nil && router.Config.Node["enable_native_protocols"] == "true" {
			return alias
		}
	}
	return name
}

func (t *Topology) multipathLink(source, target string) *link.AbstractLink {
	source, target = t.resolvePathNodeName(source), t.resolvePathNodeName(target)
	if edge := t.AllLinksMap[source][target]; edge != nil {
		return edge
	}
	return t.AllLinksMap[target][source]
}

func (t *Topology) multipathInput() string {
	return filepath.Join(configs.TopConfiguration.PathConfig.ResourcesPath, "multipath/complex",
		configs.TopConfiguration.StartTopologyParams.PathValidationParams.MultipathConfig.MultipathFileName)
}

func segmentRecord(segment *entities.Segment) []int {
	row := []int{segment.Id, segment.FinalDestinationIndex, segment.Depth, segment.ParentId, len(segment.Path)}
	for _, n := range segment.Path {
		row = append(row, n.Index)
	}
	return row
}

func (t *Topology) pathOutputLinks(paths []*entities.Path, source string, destination int) ([]int, error) {
	unique := map[int]struct{}{}
	for _, path := range paths {
		for i := 0; i+1 < len(path.NodeList); i++ {
			if path.NodeList[i].NodeName != source {
				continue
			}
			target := path.NodeList[i+1].NodeName
			actualSource, actualTarget := t.resolvePathNodeName(source), t.resolvePathNodeName(target)
			if edge := t.AllLinksMap[actualSource][actualTarget]; edge != nil {
				unique[edge.SourceInterface.LinkIdentifier] = struct{}{}
			} else if edge := t.AllLinksMap[actualTarget][actualSource]; edge != nil {
				unique[edge.TargetInterface.LinkIdentifier] = struct{}{}
			} else {
				return nil, fmt.Errorf("no link between %s and %s", source, target)
			}
		}
	}
	if len(unique) == 0 {
		return nil, nil
	}
	ids := []int{}
	for id := range unique {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return append([]int{destination, len(ids)}, ids...), nil
}

func (t *Topology) GenerateAtlasSegmentsAndOutputLinkIdentifiers() error {
	if _, ok := t.topologyInitSteps[GenerateAtlasSegmentsAndOutputLinkIdentifiers]; ok {
		return nil
	}
	paths, segments, nodeSegments, params := generate.GenerateAtlasPathsAndSegmentsViaPathsFile(t.multipathInput())
	cfg, err := t.nodeConfiguration(params.Source)
	if err != nil {
		return err
	}
	row, err := t.pathOutputLinks(paths, params.Source, params.DestinationIndex)
	if err != nil {
		return err
	}
	cfg.Multipath["output_links"] = [][]int{}
	if row != nil {
		cfg.Multipath["output_links"] = append(cfg.Multipath["output_links"], row)
	}
	cfg.Multipath["source_segments"] = [][]int{}
	for _, segment := range segments {
		cfg.Multipath["source_segments"] = append(cfg.Multipath["source_segments"], segmentRecord(segment))
	}
	for name, segments := range nodeSegments {
		if name == params.Source {
			continue
		}
		cfg, err := t.nodeConfiguration(name)
		if err != nil {
			return err
		}
		cfg.Multipath["intermediate_segments"] = [][]int{}
		for _, segment := range segments {
			cfg.Multipath["intermediate_segments"] = append(cfg.Multipath["intermediate_segments"], segmentRecord(segment))
		}
	}
	t.topologyInitSteps[GenerateAtlasSegmentsAndOutputLinkIdentifiers] = struct{}{}
	return nil
}

func (t *Topology) GenerateMultipathSelirPathsAndOutputLinkIdentifiers() error {
	if _, ok := t.topologyInitSteps[GenerateMultipathSelirPathsAndOutputLinkIdentifiers]; ok {
		return nil
	}
	graph, paths, nodeMapping, source, destination := generate.GenerateMultipathSelirMultipathsViaPathsFile(t.multipathInput())
	sourceID, err := textutil.NumberFromString(source)
	if err != nil {
		return err
	}
	destinationID, err := textutil.NumberFromString(destination)
	if err != nil {
		return err
	}
	for name, relationships := range graph.RelationshipMapping {
		cfg, err := t.nodeConfiguration(name)
		if err != nil {
			return err
		}
		cfg.Multipath["relationships"] = [][]int{}
		for _, rel := range relationships {
			row := []int{rel.SplitNodeId, rel.ForwardingTargetId, rel.NumberOfPaths}
			row = append(row, (*rel.PathIds)...)
			cfg.Multipath["relationships"] = append(cfg.Multipath["relationships"], row)
		}
	}
	sourceCfg, err := t.nodeConfiguration(source)
	if err != nil {
		return err
	}
	sourceCfg.Routing["multipath"] = []nodeconfig.Route{}
	for _, path := range paths {
		r := nodeconfig.Route{Source: sourceID, Destination: destinationID, LinkIDs: []int{}, NodeIDs: []int{}}
		for i := 0; i+1 < len(path.NodeList); i++ {
			from, to := path.NodeList[i], path.NodeList[i+1]
			edge := t.multipathLink(from.NodeName, to.NodeName)
			if edge == nil {
				return fmt.Errorf("no link between %s and %s", from.NodeName, to.NodeName)
			}
			// 保留原多路径路由条目的链路编号约定。
			r.LinkIDs = append(r.LinkIDs, edge.SourceInterface.LinkIdentifier)
			r.NodeIDs = append(r.NodeIDs, to.Index)
		}
		sourceCfg.Routing["multipath"] = append(sourceCfg.Routing["multipath"], r)
	}
	for _, abstract := range t.AllAbstractNodes {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		n.Config.Multipath["path_count"] = [][]int{{len(paths)}}
	}
	for name := range nodeMapping {
		cfg, err := t.nodeConfiguration(name)
		if err != nil {
			return err
		}
		row, err := t.pathOutputLinks(paths, name, destinationID)
		if err != nil {
			return err
		}
		cfg.Multipath["output_links"] = [][]int{}
		if row != nil {
			cfg.Multipath["output_links"] = append(cfg.Multipath["output_links"], row)
		}
	}
	t.topologyInitSteps[GenerateMultipathSelirPathsAndOutputLinkIdentifiers] = struct{}{}
	return nil
}
