package entities

import (
	"fmt"
	"math/rand"
	"strings"
	"zhanghefan123/security_topology/modules/entities/real_entities/online/types"
)

type SimPath struct {
	PathId                 int                                 // 路径的唯一 id
	NodeList               []*SimAbstractNode                  // 可以是两种不同的 router
	PvRouters              []*SimPathValidationRouter          // 这条路径上所有的 pv router
	PvRoutersMapping       map[string]*SimPathValidationRouter // 这条路径上所有的 pv router 的 mapping
	Edges                  []*SimEdge                          // 这条路径上所有的 directed pv link
	EdgeMapping            map[string]*SimEdge                 // 从 description 到 directed pv link 的 mapping
	NodeNameToIndexMapping map[string]int                      // 从节点的名称到对应索引
	Weights                []float64                           // 这条路径的历史权重
	ExploreProbabilities   []float64                           // 根据 weight 算出来的当前应该选的路径的概率
	Gains                  []float64                           // 这条路径的增益，增益是根据这条路径上所有 directed pv link 的 gain 算出来的
	Score                  float64                             // 用来进行排序的
	Description            string                              // 对这条路径的唯一描述
	AverageCorruptRatio    float64
	AverageDropRatio       float64
}

func NewSimPath() *SimPath {
	return &SimPath{
		NodeList:               make([]*SimAbstractNode, 0),
		PvRouters:              make([]*SimPathValidationRouter, 0),
		PvRoutersMapping:       make(map[string]*SimPathValidationRouter),
		Edges:                  make([]*SimEdge, 0),
		EdgeMapping:            make(map[string]*SimEdge),
		NodeNameToIndexMapping: make(map[string]int),
		Weights:                make([]float64, 0),
		ExploreProbabilities:   make([]float64, 0),
		Gains:                  make([]float64, 0),
		AverageCorruptRatio:    0,
		AverageDropRatio:       0,
	}
}

func (simPath *SimPath) GetPathDescription() (string, error) {
	if len(simPath.Edges) == 0 {
		return "", fmt.Errorf("empty edge path")
	}
	ids := make([]string, 0, len(simPath.Edges))
	for _, edge := range simPath.Edges {
		ids = append(ids, edge.Description)
	}
	return strings.Join(ids, ","), nil
}

func (simPath *SimPath) GetEdges() ([]*SimEdge, map[string]*SimEdge) {
	return simPath.Edges, simPath.EdgeMapping
}

func (simPath *SimPath) GetPvRouters() ([]*SimPathValidationRouter, map[string]*SimPathValidationRouter) {
	return simPath.PvRouters, simPath.PvRoutersMapping
}

// CalculateGain calculate the gain of this path based on the weights of the edges in this path
func (simPath *SimPath) CalculateGain(epoch int, mode types.GainCalculationMode) float64 {
	// 问题1: 这里应该到底怎么进行增益的计算
	var pathGain = 0.0
	if mode == types.GainCalculationMode_SumEdgeGains {
		for _, directedPvLink := range simPath.Edges {
			pathGain = pathGain + directedPvLink.RectifiedGains[epoch]
		}
		return pathGain
	} else {
		for _, directedPvLink := range simPath.Edges {
			pathGain = pathGain + directedPvLink.RectifiedGains[epoch]
		}
		for _, pvRouter := range simPath.PvRouters {
			pathGain = pathGain + pvRouter.RectifiedGains[epoch]
		}
		return pathGain
	}
}

// 路径直接持有边，不再从中间节点推导验证段。
func (simPath *SimPath) CalculateScore() {
	simPath.Score = 0
	for _, edge := range simPath.Edges {
		simPath.Score += edge.LossProbability()
	}
}

func (simPath *SimPath) GenerateSampleSequence(batchSize int, simlulationStrategy types.SimStrategy) ([]int, error) {
	sequence := make([]int, batchSize)
	if simlulationStrategy == types.SimStrategy_PerBatchBloomFilter {
		numRouters := len(simPath.PvRouters)
		if numRouters == 0 {
			return nil, fmt.Errorf("BloomFilter sampling requires an intermediate validation router")
		}
		// 1. 确定性分配：确保每个 Router 分配到的次数尽可能相等
		for i := 0; i < batchSize; i++ {
			sequence[i] = i % numRouters
		}

		// 2. 随机洗牌：打乱顺序，让攻击者无法预测
		// 使用加密安全的随机数种子更佳
		rand.Shuffle(len(sequence), func(i, j int) {
			sequence[i], sequence[j] = sequence[j], sequence[i]
		})

		return sequence, nil
	} else if simlulationStrategy == types.SimStrategy_PerPacketAck {
		numNodes := len(simPath.PvRouters) + 1 // +1 是最后的目的节点也可能是采样的节点
		// 1. 确定性分配：确保每个 Router 分配到的次数尽可能相等
		for i := 0; i < batchSize; i++ {
			sequence[i] = i % numNodes
		}

		// 2. 随机洗牌：打乱顺序，让攻击者无法预测
		// 使用加密安全的随机数种子更佳
		rand.Shuffle(len(sequence), func(i, j int) {
			sequence[i], sequence[j] = sequence[j], sequence[i]
		})

		return sequence, nil
	} else {
		return sequence, fmt.Errorf("not supported simulation type")
	}
}

func SamePath(pathA, pathB *SimPath) bool {
	return pathA.Description == pathB.Description
}
