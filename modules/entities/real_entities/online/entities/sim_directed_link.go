package entities

import (
	"math/rand"
	"zhanghefan123/security_topology/modules/entities/real_entities/online/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

type SimDirectedLinkBase struct {
	Type   types.SimDirectedLinkType
	Source *SimAbstractNode
	Target *SimAbstractNode
}

func (simDirectedLinkBase *SimDirectedLinkBase) GetSourceAndTargetNames() (string, string, error) {
	sourceName, err := simDirectedLinkBase.Source.GetSimNodeName()
	if err != nil {
		return "", "", err
	}
	targetName, err := simDirectedLinkBase.Target.GetSimNodeName()
	if err != nil {
		return "", "", err
	}
	return sourceName, targetName, nil
}

func NewSimDirectedLinkBase(linkType types.SimDirectedLinkType, source *SimAbstractNode, target *SimAbstractNode) *SimDirectedLinkBase {
	return &SimDirectedLinkBase{
		Type:   linkType,
		Source: source,
		Target: target,
	}
}

type SimEdge struct {
	*SimDirectedLinkBase
	LinkType               types.SimDirectedLinkType // 链路的类型
	Fault                  nodeconfig.EdgeFault
	Weights                []float64 // 随时间 t 变化
	LegalRatios            []float64 // 随时间 t 变化
	IllegalRatios          []float64 // 非法率
	ExploreProbabilities   []float64 // 探索概率
	RectifiedGains         []float64 // 修正增益
	RectifiedLosses        []float64 // 损失
	CurrentEdgeProbability float64   // 为了 decomposition 而设置的一个临时变量
	Description            string    // 对这个 directed pv link 的唯一描述
}

// NewSimEdge 进行新的抽象链路的创建
func NewSimEdge(linkType types.SimDirectedLinkType, pvLinkDescription string, source *SimAbstractNode, target *SimAbstractNode, fault nodeconfig.EdgeFault) *SimEdge {
	return &SimEdge{
		LinkType:             linkType,
		SimDirectedLinkBase:  NewSimDirectedLinkBase(types.SimDirectedLinkType_SimDirectedPvLink, source, target),
		Fault:                fault,
		Weights:              make([]float64, 0),
		LegalRatios:          make([]float64, 0),
		IllegalRatios:        make([]float64, 0),
		ExploreProbabilities: make([]float64, 0),
		RectifiedGains:       make([]float64, 0),
		RectifiedLosses:      make([]float64, 0),
		Description:          pvLinkDescription,
	}
}

// Inject 在边传输时注入，ACK 不参与；返回 true 表示丢弃。
func (edge *SimEdge) Inject(packet *SimPacket) bool {
	if packet.Type != types.SimPacketType_DataPacket {
		return false
	}
	if rand.Intn(1000000) < edge.Fault.DropPPM {
		return true
	}
	if rand.Intn(1000000) < edge.Fault.CorruptPPM {
		packet.IsCorrupted = true
	}
	return false
}

func (edge *SimEdge) LossProbability() float64 {
	drop := float64(edge.Fault.DropPPM) / 1000000
	return drop + (1-drop)*float64(edge.Fault.CorruptPPM)/1000000
}
