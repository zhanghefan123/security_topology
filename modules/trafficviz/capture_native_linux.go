package trafficviz

import (
	"encoding/binary"
	mabparams "zhanghefan123/security_topology/services/http_server/params/mab"
)

const (
	nativeNextHeader       = 253
	nativeWireVersion      = 2
	nativeMagic            = 0x50565431
	nativeWrapper          = 8 // pvt_payload；无外层 UDP。
	nativeMABProtocol      = 16
	nativeMABDataEtherType = 0x88b6 // pv_transport.h: PVT_MAB_DATA_ETH；反馈为 0x88b7。
	nativeMABRunMagic      = 0x4d32 // sec_path_mab/common.h：含运行身份的报文布局。
	nativeMABRunVersion    = 1
)

// nativeInnerIPv4 对照内核各数据头及 pv_transport_deliver；不验证密码学证明。
// 自定义长度字段使用宿主字节序（节点与采样器共享宿主内核），tot_len、
// native magic 及内层 IPv4 使用网络字节序。控制/反馈帧及 pv0 的普通 IPv4 不匹配。
func nativeInnerIPv4(b []byte, protocol byte) ([]byte, int) {
	header, total := nativeHeaderLengths(b, protocol)
	if header == 0 || total > len(b) || total < header+nativeWrapper+20 {
		return nil, 0
	}
	// 外层分片没有完整封装；只保留未分片报文，允许 DF 标志。
	fragmentOffset := 4
	if protocol == nativeMABProtocol {
		fragmentOffset = 30
	}
	if binary.BigEndian.Uint16(b[fragmentOffset:fragmentOffset+2])&0x3fff != 0 {
		return nil, 0
	}
	marker := b[header : header+nativeWrapper]
	if binary.BigEndian.Uint32(marker[:4]) != nativeMagic || marker[4] != nativeWireVersion ||
		marker[5] != protocol || binary.BigEndian.Uint16(marker[6:8]) != 0 {
		return nil, 0
	}
	inner := b[header+nativeWrapper : total]
	if inner[0]>>4 != 4 || int(binary.BigEndian.Uint16(inner[2:4])) != len(inner) {
		return nil, 0
	}
	// IHL、分片偏移、地址和业务端口继续交给公共 IPv4 匹配器检查。
	return inner, total
}

// 各协议只负责确定数据头边界，随后共用 native v2 标记和内层 IP 解析。
// 布局来源：headers/protocols/{lir,icing,opt,selir,epic,atlas}/header.h
// 多路径 SELiR 使用 headers/protocols/selir/multipath/header.h。
// 以及对应 make_skb/get_*_header_size；长度单位均为字节。
func nativeHeaderLengths(b []byte, protocol byte) (header, total int) {
	if protocol == nativeMABProtocol {
		return nativeMABHeaderLengths(b)
	}
	if len(b) < 22 || b[0]>>4 != protocol || b[3] != nativeNextHeader {
		return 0, 0
	}
	u16 := func(offset int) int { return int(binary.NativeEndian.Uint16(b[offset : offset+2])) }
	header, total = u16(12), int(binary.BigEndian.Uint16(b[14:16]))
	switch protocol {
	case 1: // LiRHeader + 单播目的节点 + Bloom filter。
		if u16(20) != 1 || u16(16) == 0 || header != 22+1+u16(16) {
			return 0, 0
		}
	case 2: // ICINGHeader + 每跳 Hop(24)、Expire(2)、Proof(16)。
		hops := u16(16)
		if hops < 1 || hops > 64 || u16(20) >= hops || header != 22+42*hops {
			return 0, 0
		}
	case 3: // OptHeader(20) + HASH/SID/TS/PVF(56) + 每跳 OPV(16)。
		hops := (header - 76) / 16
		if header < 92 || (header-76)%16 != 0 || hops > 64 || u16(18) >= hops {
			return 0, 0
		}
	case 7: // FastSELiRHeader(22) + SID/TS/HVF/DVF(56) + PPF；快慢版共用。
		header, total = u16(10), int(binary.BigEndian.Uint16(b[12:14]))
		if u16(16) != 1 || u16(14) == 0 || header != 78+u16(14) {
			return 0, 0
		}
	case 12: // EpicHeader(22) + 路径/验证元数据(48) + 每跳 HI(6)、验证字段(5)。
		// EPIC 数据头不保存目的节点的逐跳字段；直连时 hops=0，
		// 到达目的节点时 current_path_index=hops，只检查目的验证字段。
		hops := u16(16) - 1
		if hops < 0 || hops > 63 || u16(18) > hops || header != 70+11*hops {
			return 0, 0
		}
	case 13: // AtlasHeader(22) + HASH/SID/TS(40) + 变长段验证字段。
		// 每段至少含起止 tag(6) 和一项 PVF(17)；只解析载荷边界，不解释段选路。
		segments := u16(16)
		if segments < 1 || header < 62+23*segments {
			return 0, 0
		}
	case 14: // MultipathSELiRHeader(28) + SID/TS/PVF(40) + 位图 + 每路径 DVF(16) + PPF。
		if len(b) < 28 {
			return 0, 0
		}
		header, total = u16(10), int(binary.BigEndian.Uint16(b[12:14]))
		paths, bitmap, ppf := u16(20), u16(22), u16(14)
		if paths < 1 || bitmap != (paths+7)/8 || ppf == 0 || header != 68+bitmap+16*paths+ppf {
			return 0, 0
		}
	default:
		return 0, 0
	}
	return header, total
}

// MAB 的完整协议号 16 由以太网类型区分，头部的 4 位 version 为 0。
// 对照 SecPathMabHeader/get_sec_path_mab_header_size 及 pvt_mab_rcv：
// 固定头 48（含 run_magic、run_version、16 字节 run_id）+ 元数据 24
// + 路径标识 2*n + PVF 16 + HVF 16*(n+1)。
// n 不含首条出链路，直连为 0；三种学习策略共用此数据布局。
// 保留位必须为零；业务统计继续按解封装后的 TCP 过滤，UDP 探测不计入。
func nativeMABHeaderLengths(b []byte) (header, total int) {
	if len(b) < 48 || b[0] != 0 || b[28] != nativeNextHeader {
		return 0, 0
	}
	// 常驻 Peer 的 run_id 可以全零；只检查布局标识，不限制实验身份。
	if binary.BigEndian.Uint16(b[6:8]) != nativeMABRunMagic ||
		binary.BigEndian.Uint16(b[8:10]) != nativeMABRunVersion {
		return 0, 0
	}
	u16 := func(offset int) int { return int(binary.NativeEndian.Uint16(b[offset : offset+2])) }
	hops := u16(42)
	header, total = u16(38), int(binary.BigEndian.Uint16(b[40:42]))
	if hops >= mabparams.MaxCandidateHops || u16(44) > hops || header != 104+18*hops {
		return 0, 0
	}
	return header, total
}
