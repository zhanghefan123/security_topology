package performance_monitor

import (
	"fmt"
	"os"

	"zhanghefan123/security_topology/cmd/variables"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/entities/types"
	fsutil "zhanghefan123/security_topology/utils/fs"
)

// RemovePerformanceMonitor 移除性能监听器
func RemovePerformanceMonitor(abstractNode *node.AbstractNode) error {
	normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return fmt.Errorf("GetNormalNodeFromAbstractNode failed: %w", err)
	}
	performanceMonitor, ok := LookupPerformanceMonitor(normalNode.ContainerName)
	if !ok || performanceMonitor == nil {
		return fmt.Errorf("performance monitor for %s not found", normalNode.ContainerName)
	}
	performanceMonitor.StopChannel <- struct{}{}
	return nil
}

// GetPerformanceMonitor 获取某个 performance monitor
func GetPerformanceMonitor(abstractNode *node.AbstractNode) (*PerformanceMonitor, error) {
	normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
	if err != nil {
		return nil, fmt.Errorf("GetNormalNodeFromAbstractNode failed: %w", err)
	}
	performanceMonitor, _ := LookupPerformanceMonitor(normalNode.ContainerName)
	return performanceMonitor, nil
}

// Inter-|   Receive                                                |  Transmit
// face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
//    lo:       0       0    0    0    0     0          0         0        0       0    0    0    0     0       0          0
//r1_idx1:    3428      34    0    0    0     0          0         0     3584      34    0    0    0     0       0          0
//r1_idx2:    3562      35    0    0    0     0          0         0     3680      34    0    0    0     0       0          0
//  eth0:    7122      73    0    0    0     0          0         0     1026      11    0    0    0     0       0          0

func KeepGettingPerformance(pm *PerformanceMonitor) {
	pm.WaitGroup.Add(1)
	go func() {
		defer pm.WaitGroup.Done()
	ForLoop:
		for {
			select {
			case <-pm.StopChannel:
				break ForLoop
			case <-pm.TimerChannel:
				// 进行接口速率的更新
				err := InterfaceRate(pm)
				if err != nil {
					monitorManagerLogger.Errorf("InterfaceRate failed: %v\n", err)
					break ForLoop
				}
				// 进行 cpu 和 内存占用的更新 (这个是通过读取文件内容知道的,不需要修改)
				err = InstanceCpuAndMemoryRatio(pm)
				if err != nil {
					monitorManagerLogger.Errorf("InstanceCpuAndMemoryRatio failed: %v\n", err)
					break ForLoop
				}
				// 进行 tcp的更新
				TcpConnectedAndHalfConnected(pm)
				// Official FISCO core no longer publishes custom consensus metrics.
				if types.IsBlockChainType(pm.NormalNode.Type) && pm.NormalNode.Type != types.NetworkNodeType_FiscoBcosNode {
					BlockHeight(pm)
					TimeoutCount(pm)
					MessageCount(pm)
					BlackListCount(pm)
				}
				// 进行队列长度的控制
				if len(pm.TimeList) == pm.FixedLength {
					pm.TimeList = pm.TimeList[1:]
					pm.TimeList = append(pm.TimeList, pm.CurrentCount)
				} else {
					pm.TimeList = append(pm.TimeList, pm.CurrentCount)
				}
				pm.CurrentCount += 1
				// fmt.Printf("Performance Monitor for container %s Write Result\n", pm.NormalNode.ContainerName)
			}
		}
	}()
}

// WriteResultIntoFile 将结果写到文件之中
func WriteResultIntoFile(pm *PerformanceMonitor) error {
	if pm.NormalNode.Type == types.NetworkNodeType_ChainMakerNode {
		return nil
	}
	directory := fmt.Sprintf("./result/result%d", variables.UserSelectedExperimentNumber)

	err := os.MkdirAll(fmt.Sprintf("%s/%s", directory, pm.NormalNode.ContainerName), os.ModePerm)
	if err != nil {
		return fmt.Errorf("mkdirall error: %v", err)
	}

	// 写入 interface_rate_list.txt
	finalString := ""
	for index := 0; index < len(pm.InterfaceRateListAll); index++ {
		if index == len(pm.InterfaceRateListAll)-1 {
			finalString += fmt.Sprintf("%f", pm.InterfaceRateListAll[index])
		} else {
			finalString += fmt.Sprintf("%f", pm.InterfaceRateListAll[index]) + ","
		}
	}
	err = fsutil.WriteStringIntoFile(fmt.Sprintf("%s/%s/interface_rate_list.txt", directory, pm.NormalNode.ContainerName), finalString)
	if err != nil {
		return fmt.Errorf("write result into file failed: %v", err)
	}

	if pm.NormalNode.Type == types.NetworkNodeType_FiscoBcosNode {
		return nil
	}

	// 写入 block_height_percentage.txt
	finalString = ""
	for index := 0; index < len(pm.BlockHeightPercentageListAll); index++ {
		if index == len(pm.BlockHeightPercentageListAll)-1 {
			finalString += fmt.Sprintf("%f", pm.BlockHeightPercentageListAll[index])
		} else {
			finalString += fmt.Sprintf("%f", pm.BlockHeightPercentageListAll[index]) + ","
		}
	}
	err = fsutil.WriteStringIntoFile(fmt.Sprintf("%s/%s/block_percentage_list.txt", directory, pm.NormalNode.ContainerName), finalString)
	if err != nil {
		return fmt.Errorf("write result into file failed: %v", err)
	}

	// 写入 block_height_difference.txt
	finalString = ""
	for index := 0; index < len(pm.BlockHeightDifferentListAll); index++ {
		if index == len(pm.BlockHeightDifferentListAll)-1 {
			finalString += fmt.Sprintf("%f", pm.BlockHeightDifferentListAll[index])
		} else {
			finalString += fmt.Sprintf("%f", pm.BlockHeightDifferentListAll[index]) + ","
		}
	}
	err = fsutil.WriteStringIntoFile(fmt.Sprintf("%s/%s/block_difference_list.txt", directory, pm.NormalNode.ContainerName), finalString)
	if err != nil {
		return fmt.Errorf("write result into file failed: %v", err)
	}

	// 写入 block_height_list_all.txt
	finalString = ""
	for index := 0; index < len(pm.BlockHeightListAll); index++ {
		if index == len(pm.BlockHeightListAll)-1 {
			finalString += fmt.Sprintf("%f", pm.BlockHeightListAll[index])
		} else {
			finalString += fmt.Sprintf("%f", pm.BlockHeightListAll[index]) + ","
		}
	}
	err = fsutil.WriteStringIntoFile(fmt.Sprintf("%s/%s/block_height_list.txt", directory, pm.NormalNode.ContainerName), finalString)
	if err != nil {
		return fmt.Errorf("write result into file failed: %v", err)
	}

	// 写入 timeout_count.txt
	finalString = ""
	for index := 0; index < len(pm.RequestTimeoutListAll); index++ {
		if index == len(pm.RequestTimeoutListAll)-1 {
			finalString += fmt.Sprintf("%d", pm.RequestTimeoutListAll[index])
		} else {
			finalString += fmt.Sprintf("%d", pm.RequestTimeoutListAll[index]) + ","
		}
	}
	err = fsutil.WriteStringIntoFile(fmt.Sprintf("%s/%s/request_timeout.txt", directory, pm.NormalNode.ContainerName), finalString)
	if err != nil {
		return fmt.Errorf("write result into file failed: %v", err)
	}

	// 写入 blacklist_count.txt
	finalString = ""
	for index := 0; index < len(pm.BlackListCountListAll); index++ {
		if index == len(pm.BlackListCountListAll)-1 {
			finalString += fmt.Sprintf("%d", pm.BlackListCountListAll[index])
		} else {
			finalString += fmt.Sprintf("%d", pm.BlackListCountListAll[index]) + ","
		}
	}
	err = fsutil.WriteStringIntoFile(fmt.Sprintf("%s/%s/black_list_count.txt", directory, pm.NormalNode.ContainerName), finalString)
	if err != nil {
		return fmt.Errorf("write result into file failed: %v", err)
	}

	return nil
}

// RemoveAllPerformanceMonitors 删除所有的 mapping 之中的 performance_monitor
func RemoveAllPerformanceMonitors() error {
	for _, containerName := range performanceMonitorNames() {
		performanceMonitor, ok := LookupPerformanceMonitor(containerName)
		if !ok || performanceMonitor == nil {
			continue
		}
		if err := WriteResultIntoFile(performanceMonitor); err != nil {
			return fmt.Errorf("write result into file error %v", err)
		}
		if err := RemovePerformanceMonitor(performanceMonitor.AbstractNode); err != nil {
			return fmt.Errorf("remove performance monitor error: %v", err)
		}
	}
	return nil
}
