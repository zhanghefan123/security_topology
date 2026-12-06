//go:build linux

package linux_tc_api

import (
	"fmt"
	"math"
	"syscall"
	"time"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
)

// InterfaceLoss 读取或修改接口出站随机丢包率（ppm）。nil 表示只读。
// 使用目标命名空间的独立句柄；已有 netem 只修改 loss，保留时延及带宽子队列。
func InterfaceLoss(pid int, ifName string, ppm *int) (int, error) {
	if pid <= 0 || ifName == "" {
		return 0, fmt.Errorf("节点未运行或接口不存在")
	}
	if ppm != nil && (*ppm < 0 || *ppm > 1000000) {
		return 0, fmt.Errorf("通用丢包率必须为 0..1000000 ppm")
	}
	ns, err := netns.GetFromPid(pid)
	if err != nil {
		return 0, err
	}
	defer ns.Close()
	h, err := netlink.NewHandleAt(ns, syscall.NETLINK_ROUTE)
	if err != nil {
		return 0, err
	}
	defer h.Close()
	if err := h.SetSocketTimeout(3 * time.Second); err != nil {
		return 0, err
	}
	device, err := h.LinkByName(ifName)
	if err != nil {
		return 0, err
	}
	read := func() (*netlink.Netem, error) {
		qdiscs, err := h.QdiscList(device)
		if err != nil {
			return nil, err
		}
		for _, q := range qdiscs {
			if q.Attrs().Parent != netlink.HANDLE_ROOT {
				continue
			}
			if n, ok := q.(*netlink.Netem); ok {
				return n, nil
			}
			if q.Type() != "noqueue" {
				return nil, fmt.Errorf("接口 %s 的根队列为 %s，不能覆盖现有队列", ifName, q.Type())
			}
		}
		return nil, nil
	}
	n, err := read()
	if err != nil {
		return 0, err
	}
	if ppm != nil {
		// 没有 netem 且要求 0% 时不创建额外队列。
		if n == nil && *ppm == 0 {
			return 0, nil
		}
		encoded := uint32(math.Round(float64(*ppm) * float64(math.MaxUint32) / 1000000))
		if n == nil {
			n = netlink.NewNetem(netlink.QdiscAttrs{LinkIndex: device.Attrs().Index,
				Handle: netlink.MakeHandle(1, 0), Parent: netlink.HANDLE_ROOT},
				netlink.NetemQdiscAttrs{Limit: math.MaxUint32})
			n.Loss = encoded
			err = h.QdiscAdd(n)
		} else {
			n.Loss, n.LossCorr = encoded, 0
			err = h.QdiscChange(n)
		}
		if err != nil {
			return 0, err
		}
		n, err = read()
		if err != nil {
			return 0, err
		}
		if n == nil {
			return 0, fmt.Errorf("设置后未读到 netem 队列")
		}
	}
	if n == nil {
		return 0, nil
	}
	actual := int(math.Round(float64(n.Loss) * 1000000 / float64(math.MaxUint32)))
	if ppm != nil && actual != *ppm {
		return actual, fmt.Errorf("通用丢包率回读不一致：请求 %d，实际 %d ppm", *ppm, actual)
	}
	return actual, nil
}
