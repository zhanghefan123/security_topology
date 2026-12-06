package entities

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	mabparams "zhanghefan123/security_topology/services/http_server/params/mab"

	"gonum.org/v1/gonum/graph/simple"
	"gonum.org/v1/gonum/graph/topo"

	"zhanghefan123/security_topology/modules/entities/real_entities/online/params"
	"zhanghefan123/security_topology/modules/entities/real_entities/online/types"
	fsutil "zhanghefan123/security_topology/utils/fs"
)

type SimGraph struct {
	RealGraph               *simple.DirectedGraph
	GraphParams             *params.GraphParams
	SourceNode              *SimAbstractNode
	DestinationNode         *SimAbstractNode
	SimAbstractNodes        []*SimAbstractNode
	Edges                   []*SimEdge
	SimAbstractNodesMapping map[string]*SimAbstractNode
	EdgeMapping             map[string]*SimEdge

	AvailablePaths       []*SimPath
	CoveragePaths        []*SimPath          // 覆盖这张图所有边的路径
	AvailablePathMapping map[string]*SimPath // 从描述到实际对象的 mapping
	CoveragePathMapping  map[string]*SimPath // 从描述到实际对象的 mapping

	TotalPathWeights float64    // 所有路径的总的权重
	SelectedPaths    []*SimPath // 整个模拟过程选择的路径序列
	Regrets          []float64  // 进行悔值的计算
	CurrentLoss      float64    // 当前的损失
}

func NewSimGraph() *SimGraph {
	return &SimGraph{
		RealGraph:               simple.NewDirectedGraph(),
		GraphParams:             &params.GraphParams{},
		SimAbstractNodes:        make([]*SimAbstractNode, 0),
		Edges:                   make([]*SimEdge, 0),
		SimAbstractNodesMapping: make(map[string]*SimAbstractNode),
		EdgeMapping:             make(map[string]*SimEdge),

		AvailablePaths:       make([]*SimPath, 0),
		CoveragePaths:        make([]*SimPath, 0),
		AvailablePathMapping: make(map[string]*SimPath),
		CoveragePathMapping:  make(map[string]*SimPath),

		TotalPathWeights: 0,
		SelectedPaths:    make([]*SimPath, 0),
		Regrets:          make([]float64, 0),
		CurrentLoss:      0,
	}
}

// IsCoveragePath 判定某条路径是否是覆盖集之中的路径
func (simGraph *SimGraph) IsCoveragePath(path *SimPath) bool {
	if _, ok := simGraph.CoveragePathMapping[path.Description]; ok {
		return true
	} else {
		return false
	}
}

// LoadGraphParamsFromConfigurationFile 从配置文件中加载图的参数信息
func (simGraph *SimGraph) LoadGraphParamsFromConfigurationFile(simulationGraphPath string) error {
	data, err := os.ReadFile(simulationGraphPath)
	if err != nil {
		return fmt.Errorf("read topology file failed, %w", err)
	}
	var schema map[string]json.RawMessage
	if err := json.Unmarshal(data, &schema); err != nil {
		return err
	}
	for _, key := range []string{"pv_links", "links", "access_links", "direct_links"} {
		if _, ok := schema[key]; ok {
			return fmt.Errorf("legacy topology %s: regenerate with edges", key)
		}
	}
	if _, ok := schema["edges"]; !ok {
		return fmt.Errorf("topology requires edges")
	}
	err = json.Unmarshal(data, simGraph.GraphParams)
	if err != nil {
		return fmt.Errorf("unmarshal binary data failed, %w", err)
	}
	return nil
}

// LoadNodesFromNodeParams 从 GraphParams 中的节点参数信息中加载图中的节点
func (simGraph *SimGraph) LoadNodesFromNodeParams() error {
	ids := map[int]bool{}
	for _, nodeParam := range simGraph.GraphParams.Nodes {
		if nodeParam.Index < 1 || ids[nodeParam.Index] {
			return fmt.Errorf("invalid or duplicate node ID")
		}
		ids[nodeParam.Index] = true
		nodeType, err := params.ResolveSimNodeType(nodeParam.Type)
		if err != nil {
			return fmt.Errorf("resolve node type failed, %w", err)
		}
		nodeName, err := params.ResolveSimNodeName(&nodeParam)
		if err != nil {
			return fmt.Errorf("resolve node name failed, %w", err)
		}
		if nodeType == types.SimNetworkNodeType_PathValidationRouter {
			// create sim abstract node in real graph
			// -----------------------------------------------------------------------------
			// create actual node
			newSimPathValidationRouter := NewSimPathValidationRouter(nodeName, nodeParam.Index)
			// create sim abstract node
			graphNode := simGraph.RealGraph.NewNode()
			simAbstractNode := NewSimAbstract(nodeType, newSimPathValidationRouter, graphNode)
			// add to list
			simGraph.SimAbstractNodes = append(simGraph.SimAbstractNodes, simAbstractNode)
			// add to mapping
			simGraph.SimAbstractNodesMapping[newSimPathValidationRouter.NodeName] = simAbstractNode
			// add node to the graph
			simGraph.RealGraph.AddNode(simAbstractNode)
			// -----------------------------------------------------------------------------
		} else if nodeType == types.SimNetworkNodeType_EndHost {
			// create actual node
			newEndHost := NewEndHost(nodeName, nodeParam.Index)
			// create sim abstract node
			graphNode := simGraph.RealGraph.NewNode()
			simAbstractNode := NewSimAbstract(nodeType, newEndHost, graphNode)
			// add to list
			simGraph.SimAbstractNodes = append(simGraph.SimAbstractNodes, simAbstractNode)
			// add to mapping
			simGraph.SimAbstractNodesMapping[newEndHost.NodeName] = simAbstractNode
			// add to graph
			simGraph.RealGraph.AddNode(simAbstractNode)
		} else {
			return fmt.Errorf("unsupported node type: %s", nodeType.String())
		}
	}
	return nil
}

// LoadSourceAndDest 从配置文件中加载源和目的节点的信息
func (simGraph *SimGraph) LoadSourceAndDest() error {
	if simGraph.GraphParams.SourceDestParams == nil {
		return fmt.Errorf("missing source_dest_params")
	}
	if sourceNode, ok := simGraph.SimAbstractNodesMapping[simGraph.GraphParams.SourceDestParams.Source]; !ok {
		return fmt.Errorf("load source failed")
	} else {
		simGraph.SourceNode = sourceNode
	}
	if destinationNode, ok := simGraph.SimAbstractNodesMapping[simGraph.GraphParams.SourceDestParams.Destination]; !ok {
		return fmt.Errorf("load destination failed")
	} else {
		simGraph.DestinationNode = destinationNode
	}
	if simGraph.SourceNode == simGraph.DestinationNode || simGraph.SourceNode.Type != types.SimNetworkNodeType_EndHost || simGraph.DestinationNode.Type != types.SimNetworkNodeType_EndHost {
		return fmt.Errorf("source and destination must be distinct EndHost nodes")
	}
	return nil
}

func (simGraph *SimGraph) LoadEdges() error {
	for _, spec := range simGraph.GraphParams.Edges {
		if spec.EdgeID == "" || simGraph.EdgeMapping[spec.EdgeID] != nil || spec.Fault == nil {
			return fmt.Errorf("missing or duplicate edge ID/fault")
		}
		if err := spec.Fault.Validate(); err != nil {
			return err
		}
		from, err := params.ResolveSimNodeName(&spec.SourceNode)
		if err != nil {
			return err
		}
		to, err := params.ResolveSimNodeName(&spec.TargetNode)
		if err != nil {
			return err
		}
		source, target := simGraph.SimAbstractNodesMapping[from], simGraph.SimAbstractNodesMapping[to]
		if source == nil || target == nil || source == target {
			return fmt.Errorf("invalid endpoints of %s", spec.EdgeID)
		}
		edge := NewSimEdge(types.SimDirectedLinkType_SimDirectedPvLink, spec.EdgeID, source, target, *spec.Fault)
		simGraph.Edges = append(simGraph.Edges, edge)
		simGraph.EdgeMapping[spec.EdgeID] = edge
		simGraph.RealGraph.SetEdge(simGraph.RealGraph.NewEdge(source, target))
	}
	return nil
}

// 枚举边序列，平行边不合并；不截断候选集合。
func (simGraph *SimGraph) CalculateAvailablePaths() error {
	if _, err := topo.Sort(simGraph.RealGraph); err != nil {
		return fmt.Errorf("topology must be a DAG: %w", err)
	}
	if simGraph.SourceNode == nil || simGraph.DestinationNode == nil || simGraph.SourceNode == simGraph.DestinationNode {
		return fmt.Errorf("invalid endpoints")
	}
	var visit func(*SimAbstractNode, []*SimEdge) error
	visit = func(node *SimAbstractNode, edges []*SimEdge) error {
		if len(edges) > mabparams.MaxCandidateHops {
			return fmt.Errorf("path exceeds the 8-bit node-ID range")
		}
		if node == simGraph.DestinationNode {
			if len(simGraph.AvailablePaths) >= 1124 {
				return fmt.Errorf("more than 1124 paths")
			}
			p := NewSimPath()
			p.NodeList = append(p.NodeList, simGraph.SourceNode)
			for i, edge := range edges {
				p.Edges = append(p.Edges, edge)
				p.EdgeMapping[edge.Description] = edge
				p.NodeList = append(p.NodeList, edge.Target)
				name, err := edge.Target.GetSimNodeName()
				if err != nil {
					return err
				}
				p.NodeNameToIndexMapping[name] = i
				if router, ok := edge.Target.ActualNode.(*SimPathValidationRouter); ok {
					p.PvRouters = append(p.PvRouters, router)
					p.PvRoutersMapping[name] = router
				}
			}
			var err error
			p.Description, err = p.GetPathDescription()
			if err != nil {
				return err
			}
			p.CalculateScore()
			simGraph.AvailablePaths = append(simGraph.AvailablePaths, p)
			simGraph.AvailablePathMapping[p.Description] = p
			return nil
		}
		for _, edge := range simGraph.Edges {
			if edge.Source == node {
				if edge.Target != simGraph.DestinationNode && edge.Target.Type != types.SimNetworkNodeType_PathValidationRouter {
					return fmt.Errorf("internal path nodes must be validation routers")
				}
				if err := visit(edge.Target, append(edges, edge)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(simGraph.SourceNode, nil); err != nil {
		return err
	}
	if len(simGraph.AvailablePaths) == 0 {
		return fmt.Errorf("no source-destination path")
	}
	used := map[string]bool{}
	for _, p := range simGraph.AvailablePaths {
		for _, edge := range p.Edges {
			used[edge.Description] = true
		}
	}
	if len(used) != len(simGraph.Edges) {
		return fmt.Errorf("every edge must belong to a source-destination path")
	}
	sort.SliceStable(simGraph.AvailablePaths, func(i, j int) bool { return simGraph.AvailablePaths[i].Score < simGraph.AvailablePaths[j].Score })
	simGraph.GraphParams.AvailablePaths = nil
	for i, p := range simGraph.AvailablePaths {
		p.PathId = i + 1
		simGraph.GraphParams.AvailablePaths = append(simGraph.GraphParams.AvailablePaths, p.Description)
	}
	return nil
}

// LoadCoveragePathsFromParams 从 GraphParams 中的覆盖路径参数信息中加载图中的覆盖路径，并更新 CoveragePaths 和 CoveragePathMapping
func (simGraph *SimGraph) LoadCoveragePathsFromParams() error {
	if len(simGraph.GraphParams.CoveragePaths) == 0 {
		simGraph.GraphParams.CoveragePaths = append([]string(nil), simGraph.GraphParams.AvailablePaths...)
	}
	// for each coverage path string, construct the coverage path and update the coverage path list and mapping
	for _, coveragePathString := range simGraph.GraphParams.CoveragePaths {
		pathDescription := ""
		routerListString := strings.Split(coveragePathString, ",")
		for index, routerName := range routerListString {
			if index != (len(routerListString) - 1) {
				pathDescription += fmt.Sprintf("%s,", routerName)
			} else {
				pathDescription += fmt.Sprintf("%s", routerName)
			}
		}
		// get the coverage path in mapping via description
		if coveragePath, ok := simGraph.AvailablePathMapping[pathDescription]; ok {
			// update the coverage paths
			simGraph.CoveragePaths = append(simGraph.CoveragePaths, coveragePath)
			// update the coverage path mapping
			simGraph.CoveragePathMapping[pathDescription] = coveragePath
		} else {
			return fmt.Errorf("k shortest paths have no path: %s", pathDescription)
		}
	}
	return nil
}

// RemovePathContainingTheLink 移除掉包含链路的路径
func (simGraph *SimGraph) RemovePathContainingTheLink(pvLink *SimEdge) {
	result := make([]*SimPath, 0)
	for _, simPath := range simGraph.AvailablePaths {
		if _, ok := simPath.EdgeMapping[pvLink.Description]; !ok {
			result = append(result, simPath)
		}
	}
	simGraph.AvailablePaths = result
}

// FindAllOutputEdges 给定一个 endhost 和 pv router 找到所有的出边
func (simGraph *SimGraph) FindAllOutputEdges(node *SimAbstractNode) ([]*SimEdge, error) {
	result := make([]*SimEdge, 0)
	for _, edge := range simGraph.Edges {
		if edge.Source == node {
			result = append(result, edge)
		}
	}
	return result, nil
}

func (simGraph *SimGraph) MarshalParamsWithPathsIntoFile(filePath string) error {
	result, err := json.Marshal(simGraph.GraphParams)
	if err != nil {
		return fmt.Errorf("marshal failed due to: %w", err)
	}
	err = fsutil.WriteStringIntoFile(filePath, string(result))
	if err != nil {
		return fmt.Errorf("write string into file failed due to %w", err)
	}
	return nil
}
