package topology

import (
	"fmt"
	"path/filepath"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/types"
	"zhanghefan123/security_topology/modules/nodeconfig"
)

// RemoveAndRegenerateMultipath 进行删除和重新生成
func (t *Topology) RemoveAndRegenerateMultipath(selectedMultipathType int, multipathFileName string) error {
	err := t.ResetMultipathConfiguration()
	if err != nil {
		return fmt.Errorf("remove %w", err)
	} else {
		topologyLogger.Debugf("reset multipath configuration\n")
	}
	err = t.RegenerateMultipathFiles(selectedMultipathType, multipathFileName)
	if err != nil {
		return fmt.Errorf("regenerate %w", err)
	} else {
		topologyLogger.Debugf("regenerate multipath configuration \n")
	}
	for _, node := range t.AllAbstractNodes {
		normalNode, err := node.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		if normalNode.Config == nil || normalNode.Config.Node["enable_path_validation"] != "true" {
			continue
		}
		nodeDir := filepath.Join(configs.TopConfiguration.PathConfig.ConfigGeneratePath, normalNode.ContainerName)
		if err := nodeconfig.Write(nodeDir, normalNode.Config); err != nil {
			return fmt.Errorf("refresh config for %s: %w", normalNode.ContainerName, err)
		}
	}
	return nil
}

// ResetMultipathConfiguration 清空内存中的多路径配置。
func (t *Topology) ResetMultipathConfiguration() error {
	for _, abstract := range t.AllAbstractNodes {
		n, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		n.Config.ResetMultipath()
	}
	delete(t.topologyInitSteps, GenerateAtlasSegmentsAndOutputLinkIdentifiers)
	delete(t.topologyInitSteps, GenerateMultipathSelirPathsAndOutputLinkIdentifiers)
	return nil
}

// RegenerateMultipathFiles 重新生成内存中的多路径配置。
func (t *Topology) RegenerateMultipathFiles(selectedMultipathType int, multipathFileName string) error {
	if selectedMultipathType == int(types.MultipathRoutingType_MultipathSelir) {
		configs.TopConfiguration.StartTopologyParams.PathValidationParams.MultipathConfig.MultipathRoutingType = selectedMultipathType
		configs.TopConfiguration.StartTopologyParams.PathValidationParams.MultipathConfig.MultipathFileName = multipathFileName
		delete(t.topologyInitSteps, GenerateMultipathSelirPathsAndOutputLinkIdentifiers)
		err := t.GenerateMultipathSelirPathsAndOutputLinkIdentifiers()
		if err != nil {
			return fmt.Errorf("generate atlas error %w", err)
		} else {
			topologyLogger.Debugf("regenerate multipath configuration for multipath selir")
		}
		return nil
	} else if selectedMultipathType == int(types.MultipathRoutingType_Atlas) {
		configs.TopConfiguration.StartTopologyParams.PathValidationParams.MultipathConfig.MultipathRoutingType = selectedMultipathType
		configs.TopConfiguration.StartTopologyParams.PathValidationParams.MultipathConfig.MultipathFileName = multipathFileName
		delete(t.topologyInitSteps, GenerateAtlasSegmentsAndOutputLinkIdentifiers)
		err := t.GenerateAtlasSegmentsAndOutputLinkIdentifiers()
		if err != nil {
			return fmt.Errorf("generate multipath selir error %w", err)
		} else {
			topologyLogger.Debugf("regenerate multipath configuration for atlas")
		}
		return nil
	} else {
		return fmt.Errorf("unsupported multipath routing type")
	}
}
