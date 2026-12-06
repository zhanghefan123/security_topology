package topology

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/volume"

	"zhanghefan123/security_topology/api/container_api"
	"zhanghefan123/security_topology/api/link_api"
	"zhanghefan123/security_topology/api/multithread"
	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/entities/abstract_entities/node"
	"zhanghefan123/security_topology/modules/webshell"
	fsutil "zhanghefan123/security_topology/utils/fs"
	"zhanghefan123/security_topology/utils/process"
)

const (
	//RemoveUring               = "RemoveUring"
	DeleteWebShells              = "DeleteWebShells"
	StopNodeContainers           = "StopNodeContainers"
	RemoveNodeContainers         = "RemoveNodeContainers"
	RemoveLinks                  = "RemoveLinks"
	RemoveChainCodeContainers    = "RemoveChainCodeContainers"
	RemoveEtcdService            = "RemoveEtcdService"
	PreserveChainMakerRun        = "PreserveChainMakerRun"
	RemoveFabricFiles            = "RemoveFabricFiles"
	RemoveVolumes                = "RemoveVolumes"
	RemoveDefaultRoutes          = "RemoveDefaultRoutes"
	RemoveAllChainCodeImages     = "RemoveAllChainCodeImages"
	RemoveAllFiscoBcosFiles      = "RemoveAllFiscoBcosFiles"
	RemoveTopologySimulationDirs = "RemoveTopologySimulationDirs"
	StopLocalServices            = "StopLocalServices"
)

// RemoveFunction 删除函数
type RemoveFunction func() error

// RemoveModule 删除模块
type RemoveModule struct {
	remove         bool           // 是否进行删除 -> 只有相应的模块启动了才需要进行删除
	removeFunction RemoveFunction // 相应的删除函数
}

// Remove 删除整个拓扑
func (t *Topology) Remove() (err error) {
	// 销毁过程中任何 panic 都不能让上层崩溃，转为错误返回
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("topology remove panicked: %v", recovered)
		}
	}()
	t.CloseTraffic()

	removeSteps := []map[string]RemoveModule{
		//{RemoveUring: RemoveModule{true, t.RemoveUring}},
		{DeleteWebShells: RemoveModule{true, t.DeleteWebShells}},
		{RemoveChainCodeContainers: RemoveModule{false, t.RemoveChaincodeContainers}},
		{StopNodeContainers: RemoveModule{true, t.StopNodeContainers}},
		{RemoveNodeContainers: RemoveModule{true, t.RemoveNodeContainers}},
		{RemoveLinks: RemoveModule{true, t.RemoveLinks}},
		{RemoveEtcdService: RemoveModule{true, t.RemoveEtcdService}},
		{PreserveChainMakerRun: RemoveModule{t.ChainMakerEnabled, t.PreserveChainMakerRun}},
		{RemoveFabricFiles: RemoveModule{t.FabricEnabled, t.RemoveFabricFiles}},
		{RemoveVolumes: RemoveModule{true, t.RemoveVolumes}},
		{RemoveDefaultRoutes: RemoveModule{t.FabricEnabled, t.RemoveDefaultRoutes}},
		{RemoveAllChainCodeImages: RemoveModule{t.FabricEnabled, t.RemoveAllChainCodeImages}},
		{RemoveAllFiscoBcosFiles: RemoveModule{t.FiscoBcosEnabled, t.RemoveAllFiscoBcosFiles}},
		{RemoveTopologySimulationDirs: RemoveModule{true, t.RemoveTopologySimulationDirs}},
	}
	err = t.removeSteps(removeSteps)
	if err != nil {
		return fmt.Errorf("remove topology error: %w", err)
	}
	return nil
}

// removeStepsNum 获取删除模块的数量
func (t *Topology) removeStepsNum(removeSteps []map[string]RemoveModule) int {
	result := 0
	for _, removeStep := range removeSteps {
		for _, removeModule := range removeStep {
			if removeModule.remove {
				result += 1
			}
		}
	}
	return result
}

// removeSteps 按步骤执行所有删除操作
func (t *Topology) removeSteps(removeSteps []map[string]RemoveModule) error {
	moduleNum := t.removeStepsNum(removeSteps)
	count := 0
	var stepErrs []error
	for _, removeStep := range removeSteps {
		for name, removeModule := range removeStep {
			if removeModule.remove {
				count += 1
				if t.Progress != nil {
					t.Progress(name, count, moduleNum)
				}
				stepStarted := time.Now()
				if stepErr := removeModule.removeFunction(); stepErr != nil {
					// 清理阶段某一步失败不应中断后续步骤，尽量清理干净后统一返回
					topologyLogger.Errorf("remove step [%s] failed, %s", name, stepErr)
					stepErrs = append(stepErrs, fmt.Errorf("remove step [%s] failed: %w", name, stepErr))
				} else {
					topologyLogger.Infof("BASE REMOVE STEP (%d/%d) => remove step [%s] success) elapsed=%s", count, moduleNum, name, time.Since(stepStarted).Round(time.Millisecond))
				}
			}
		}
	}
	return errors.Join(stepErrs...)
}

//func (t *Topology) RemoveUring() error {
//	if _, ok := t.topologyStopSteps[RemoveUring]; ok {
//		topologyLogger.Debugf("already remove uring")
//		return nil
//	}
//
//	for _, abstractNode := range t.AllAbstractNodes {
//		normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
//		if err != nil {
//			return fmt.Errorf("get normal node from abstract node failed: %w", err)
//		}
//		if normalNode.Type == types.NetworkNodeType_LirNode {
//			err = apis.RemoveUring(normalNode.Id)
//			if err != nil {
//				return fmt.Errorf("remove uring failed: %w", err)
//			}
//		}
//	}
//
//	t.topologyStopSteps[RemoveUring] = struct{}{}
//	topologyLogger.Debugf("remove uring")
//	return nil
//}

// DeleteWebShells 进行所有的 web shell 的删除
func (t *Topology) DeleteWebShells() error {
	if _, ok := t.topologyStopSteps[DeleteWebShells]; ok {
		topologyLogger.Debugf("already delete web shells")
		return nil
	}

	if err := webshell.StopAllWebShells(); err != nil {
		return err
	}

	t.topologyStopSteps[DeleteWebShells] = struct{}{}
	topologyLogger.Debugf("delete web shells")
	return nil
}

// StopNodeContainers 进行容器的停止
func (t *Topology) StopNodeContainers() error {
	if _, ok := t.topologyStopSteps[StopNodeContainers]; ok {
		return nil
	}
	settings, err := configs.TopConfiguration.StartTopologyParams.ServicesConfig.Cleanup.Normalized()
	if err != nil {
		return err
	}
	ctx, cancel, err := settings.NewContext()
	if err != nil {
		return err
	}
	defer cancel()
	options := multithread.Options{Concurrency: settings.ContainerConcurrency, FailurePolicy: multithread.ContinueOnError}
	err = multithread.RunBounded(ctx, "stop nodes", func(ctx context.Context, abstract *node.AbstractNode) error {
		return container_api.StopContainer(ctx, t.client, abstract)
	}, t.AllAbstractNodes, options, topologyLogger)
	if err != nil {
		return err
	}
	t.topologyStopSteps[StopNodeContainers] = struct{}{}
	return nil
}

// RemoveNodeContainers 进行容器的删除
func (t *Topology) RemoveNodeContainers() error {
	if _, ok := t.topologyStopSteps[RemoveNodeContainers]; ok {
		return nil
	}
	settings, err := configs.TopConfiguration.StartTopologyParams.ServicesConfig.Cleanup.Normalized()
	if err != nil {
		return err
	}
	ctx, cancel, err := settings.NewContext()
	if err != nil {
		return err
	}
	defer cancel()
	options := multithread.Options{Concurrency: settings.ContainerConcurrency, FailurePolicy: multithread.ContinueOnError}
	err = multithread.RunBounded(ctx, "remove nodes", func(ctx context.Context, abstract *node.AbstractNode) error {
		return container_api.RemoveContainer(ctx, t.client, abstract)
	}, t.AllAbstractNodes, options, topologyLogger)
	if err != nil {
		return err
	}
	t.topologyStopSteps[RemoveNodeContainers] = struct{}{}
	return nil
}

// RemoveEtcdService 进行 etcd 服务的关闭
func (t *Topology) RemoveEtcdService() error {
	if _, ok := t.topologyStopSteps[RemoveEtcdService]; ok {
		topologyLogger.Debugf("already execute remove etcd service")
		return nil
	}

	// 创建过程中途失败时 etcd 服务可能尚未创建，直接跳过
	if t.abstractEtcdService == nil {
		topologyLogger.Debugf("etcd service was not created, skip remove etcd service")
		return nil
	}

	ctx, cancel, err := configs.TopConfiguration.StartTopologyParams.ServicesConfig.Cleanup.NewContext()
	if err != nil {
		return err
	}
	defer cancel()
	err = container_api.StopContainer(ctx, t.client, t.abstractEtcdService)
	if err != nil {
		return fmt.Errorf("stop etcd service failed: %w", err)
	}
	err = container_api.RemoveContainer(ctx, t.client, t.abstractEtcdService)
	if err != nil {
		return fmt.Errorf("remove etcd service failed: %w", err)
	}

	t.topologyStopSteps[RemoveEtcdService] = struct{}{}
	topologyLogger.Debugf("execute remove etcd service")

	return nil
}

// RemoveLinks 进行链路的删除
func (t *Topology) RemoveLinks() error {
	if _, ok := t.topologyStopSteps[RemoveLinks]; ok {
		return nil
	}
	settings, err := configs.TopConfiguration.StartTopologyParams.ServicesConfig.Cleanup.Normalized()
	if err != nil {
		return err
	}
	ctx, cancel, err := settings.NewContext()
	if err != nil {
		return err
	}
	defer cancel()
	if err := link_api.RemoveVethPairs(ctx, t.Links, settings.LinkConcurrency); err != nil {
		return err
	}
	t.topologyStopSteps[RemoveLinks] = struct{}{}
	return nil
}

// RemoveChaincodeContainers 删除 fabric 链码对应的容器
func (t *Topology) RemoveChaincodeContainers() error {
	if _, ok := t.topologyStopSteps[RemoveChainCodeContainers]; ok {
		topologyLogger.Debugf("already execute remove chaincode containers")
		return nil
	}

	chainCodeContainerFilter := filters.NewArgs(filters.KeyValuePair{
		Key:   "name",
		Value: "dev-peer",
	})

	containers, err := t.client.ContainerList(context.Background(), dockerTypes.ContainerListOptions{
		All:     true,
		Filters: chainCodeContainerFilter,
	})
	if err != nil {
		return fmt.Errorf("get chaincode containers failed: %w", err)
	}

	for _, chainCodeContainer := range containers {
		err = t.client.ContainerStop(
			context.Background(),
			chainCodeContainer.ID,
			container.StopOptions{})
		if err != nil {
			return fmt.Errorf("stop container error: %w", err)
		}
		err = t.client.ContainerRemove(
			context.Background(),
			chainCodeContainer.ID,
			dockerTypes.ContainerRemoveOptions{})
		if err != nil {
			return fmt.Errorf("container remove failed: %v", err)
		}
	}

	t.topologyStopSteps[RemoveChainCodeContainers] = struct{}{}
	topologyLogger.Debugf("execute remove chaincode containers")

	return nil
}

// PreserveChainMakerRun keeps identities, databases and logs together for inspection.
func (t *Topology) PreserveChainMakerRun() error {
	if run := t.TopologyStartParams.ChainMakerRuntime; run != nil {
		topologyLogger.Debugf("retained ChainMaker run %s at %s", run.ID, run.Root)
	}
	t.topologyStopSteps[PreserveChainMakerRun] = struct{}{}
	return nil
}

// RemoveFabricFiles 进行 Fabric 所生成的配置文件的删除
func (t *Topology) RemoveFabricFiles() error {
	if _, ok := t.topologyStopSteps[RemoveFabricFiles]; ok {
		topologyLogger.Debugf("already execute remove fabric files")
		return nil
	}

	testNetworkPath := configs.TopConfiguration.PathConfig.FabricNetworkPath
	organizationsPath := path.Join(testNetworkPath, "organizations")
	ordererOrganizationsPath := path.Join(organizationsPath, "ordererOrganizations")
	peerOrganizationsPath := path.Join(organizationsPath, "peerOrganizations")
	cryptogenFiles := path.Join(organizationsPath, "cryptogen/")

	// 使用 os.RemoveAll 删除目录，避免依赖 Linux 专有的 rm 命令且更安全
	var err error
	for _, dirToRemove := range []string{ordererOrganizationsPath, peerOrganizationsPath} {
		if err = os.RemoveAll(dirToRemove); err != nil {
			return fmt.Errorf("remove fabric files failed: %w", err)
		}
	}

	// 不能使用 rm -rf * go 无法识别
	err = fsutil.ClearDir(cryptogenFiles)
	if err != nil {
		return fmt.Errorf("remove fabric files failed: %w", err)
	}

	t.topologyStopSteps[RemoveFabricFiles] = struct{}{}
	topologyLogger.Debugf("execute remove fabric files")
	return nil
}

// RemoveVolumes 删除所有的容器卷映射
func (t *Topology) RemoveVolumes() error {
	if _, ok := t.topologyStopSteps[RemoveVolumes]; ok {
		topologyLogger.Debugf("already execute remove volumes")
		return nil
	}

	volumes, err := t.client.VolumeList(context.Background(), volume.ListOptions{})
	if err != nil {
		return fmt.Errorf("get volumes failed: %w", err)
	}
	for _, dockerVolume := range volumes.Volumes {
		err = t.client.VolumeRemove(context.Background(), dockerVolume.Name, true)
		if err != nil {
			return fmt.Errorf("remove volume %s failed: %w", dockerVolume.Name, err)
		}
	}

	t.topologyStopSteps[RemoveVolumes] = struct{}{}
	topologyLogger.Debugf("execute remove volumes")
	return nil
}

// RemoveDefaultRoutes 删除 fabric 的默认路由
func (t *Topology) RemoveDefaultRoutes() error {
	if _, ok := t.topologyStopSteps[RemoveDefaultRoutes]; ok {
		topologyLogger.Debugf("already execute remove default routes")
		return nil
	}

	// 只需要到 peer 以及到第一个 orderer 的路由即可  (一定要等路由收敛之后再安装链码)
	// -----------------------------------------------------------------
	for _, abstractNode := range t.FabricPeerAbstractNodes {
		normalNode, err := abstractNode.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		firstInterface := normalNode.Interfaces[0]
		deleteRouteCommand := fmt.Sprintf("del -host %s gw %s", strings.SplitN(firstInterface.SourceIpv4Addr, "/", 2)[0], normalNode.DockerZeroNetworkAddress)
		topologyLogger.Debug(deleteRouteCommand)
		err = process.Command("route", strings.Split(deleteRouteCommand, " "))
		if err != nil {
			return fmt.Errorf("del default route failed: %w", err)
		}
	}

	t.topologyStopSteps[RemoveDefaultRoutes] = struct{}{}
	topologyLogger.Debugf("execute remove default routes")
	return nil
}

// RemoveAllChainCodeImages 删除 chaincode 镜像
func (t *Topology) RemoveAllChainCodeImages() error {
	if _, ok := t.topologyStopSteps[RemoveAllChainCodeImages]; ok {
		topologyLogger.Debugf("already execute remove all chaincode images")
		return nil
	}

	images, err := t.client.ImageList(context.Background(), dockerTypes.ImageListOptions{})
	if err != nil {
		return fmt.Errorf("get chaincode images failed: %w", err)
	}

	for _, image := range images {
		if len(image.RepoTags) != 0 {
			if strings.Contains(image.RepoTags[0], "dev-peer") {
				_, err = t.client.ImageRemove(context.Background(), image.ID, dockerTypes.ImageRemoveOptions{
					Force:         true,
					PruneChildren: true,
				})
				if err != nil {
					return fmt.Errorf("remove chaincode image failed: %w", err)
				}
				topologyLogger.Debugf("remove chaincode image %s success\n", image.RepoTags[0])
			}
		}
	}

	t.topologyStopSteps[RemoveAllChainCodeImages] = struct{}{}
	topologyLogger.Debugf("execute remove all chaincode images")
	return nil
}

// RemoveAllFiscoBcosFiles 删除 fisco bcos example 下的文件
func (t *Topology) RemoveAllFiscoBcosFiles() error {
	if _, ok := t.topologyStopSteps[RemoveAllFiscoBcosFiles]; ok {
		topologyLogger.Debugf("already remove all fisco bcos files")
		return nil
	}

	dirToDelete := filepath.Join(configs.TopConfiguration.PathConfig.FiscoBcosExamplePath, "nodes/")
	err := os.RemoveAll(dirToDelete)
	if err != nil {
		return fmt.Errorf("failed to delete the fisco bcos generated files")
	}

	t.topologyStopSteps[RemoveAllFiscoBcosFiles] = struct{}{}
	return nil
}

// RemoveTopologySimulationDirs only removes this topology's network configuration.
// ChainMaker runs and directories belonging to other experiments are retained.
func (t *Topology) RemoveTopologySimulationDirs() error {
	if _, done := t.topologyStopSteps[RemoveTopologySimulationDirs]; done {
		return nil
	}
	if _, removed := t.topologyStopSteps[RemoveNodeContainers]; !removed {
		return fmt.Errorf("preserving simulation files because node removal has not completed")
	}
	if t.abstractEtcdService != nil {
		if _, removed := t.topologyStopSteps[RemoveEtcdService]; !removed {
			return fmt.Errorf("preserving simulation files because etcd removal has not completed")
		}
	}
	root := configs.TopConfiguration.PathConfig.ConfigGeneratePath
	if root == "" {
		return fmt.Errorf("empty simulation directory")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if root == filepath.Dir(root) {
		return fmt.Errorf("refusing to clean filesystem root")
	}
	// Even stopped containers hold mounts. Check all containers before deleting.
	containers, err := t.client.ContainerList(context.Background(), dockerTypes.ContainerListOptions{All: true})
	if err != nil {
		return fmt.Errorf("check remaining container mounts: %w", err)
	}
	// Etcd does not own a generated node directory under ConfigGeneratePath.
	// Its container is removed separately by RemoveEtcdService.
	for _, abstract := range t.AllAbstractNodes {
		normal, err := abstract.GetNormalNodeFromAbstractNode()
		if err != nil {
			return err
		}
		name := normal.ContainerName
		if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) || strings.EqualFold(name, "chainmaker") {
			return fmt.Errorf("invalid generated directory name %q", name)
		}
		target := filepath.Join(root, name)
		resolved, err := filepath.EvalSymlinks(target)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, resolved)
		if err != nil || rel != name {
			return fmt.Errorf("generated directory escapes its owned path: %s", target)
		}
		for _, c := range containers {
			for _, mount := range c.Mounts {
				if mount.Source == "" {
					continue
				}
				source, err := filepath.EvalSymlinks(mount.Source)
				if err != nil {
					return fmt.Errorf("resolve container mount %s: %w", mount.Source, err)
				}
				if pathsOverlap(source, resolved) {
					return fmt.Errorf("preserving %s: still mounted by container %s", target, c.ID)
				}
			}
		}
		if err := os.RemoveAll(target); err != nil {
			return err
		}
	}
	t.topologyStopSteps[RemoveTopologySimulationDirs] = struct{}{}
	return nil
}

func pathsOverlap(first, second string) bool {
	for _, pair := range [][2]string{{first, second}, {second, first}} {
		rel, err := filepath.Rel(pair[0], pair[1])
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}
