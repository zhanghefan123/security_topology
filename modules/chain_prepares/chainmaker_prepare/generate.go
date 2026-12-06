package chainmaker_prepare

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/docker/docker/pkg/fileutils"

	"zhanghefan123/security_topology/configs"
	"zhanghefan123/security_topology/modules/chain_prepares/chainmaker_runtime"
	fsutil "zhanghefan123/security_topology/utils/fs"
)

const (
	monitorPort             = 14321
	pprofPort               = 24321
	trustedPort             = 13301
	enableVmGo              = "false"
	vmGoContainerNamePrefix = "chainmaker-vm-go-container"
)

const (
	InitializePathMap     = "InitializePathMap"
	GenerateCertFiles     = "GenerateCertFiles"
	ResolvePeerIds        = "ResolvePeerIds"
	GenerateLogYml        = "GenerateLogYml"
	GenerateBcTemplate    = "GenerateBcTemplate"
	GenerateBcYml         = "GenerateBcYml"
	ModifyBcYml           = "ModifyBcYml"
	GenerateChainMakerYml = "GenerateChainMakerYml"
	GenerateSDKConfig     = "GenerateSDKConfig"
	ValidatePreparedFiles = "ValidatePreparedFiles"
)

const (
	Resources               = "Resources"
	Templates               = "Templates"
	BuildCryptoConfig       = "BuildCryptoConfig"
	ChainMakerCryptoGenBin  = "ChainMakerCryptoGenBin"
	CryptoConfigOldFileName = "CryptoConfigOldFileName"
	CryptoConfigNewFileName = "CryptoConfigNewFileName"
	PKCS11OldFileName       = "PKCS11OldFileName"
	PKCS11NewFileName       = "PKCS11NewFileName"
	FrontPartOfBCFile       = "FrontPartOfBCFile"
	BackPartOfBCFile        = "BackPartOfBCFile"
)

type GenerateFunction func() error

func (p *ChainMakerPrepare) Generate() (err error) {
	if p.Runtime != nil {
		return fmt.Errorf("ChainMaker preparation already attempted; create a new preparation for a new run")
	}
	if p.nodeCount < 1 || len(p.ipv4Addresses) != p.nodeCount {
		return fmt.Errorf("invalid ChainMaker node/address count")
	}
	if p.selectedConsensusType != 1 && p.selectedConsensusType != 4 {
		return fmt.Errorf("unsupported ChainMaker consensus type")
	}
	if p.selectedConsensusType == 1 {
		if err := configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.ValidateTBFT(); err != nil {
			return fmt.Errorf("invalid ChainMaker TBFT configuration: %w", err)
		}
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("ChainMaker preparation panicked: %v", recovered)
		}
		if err != nil && p.Runtime != nil {
			if recordErr := p.Runtime.Fail(err); recordErr != nil {
				err = fmt.Errorf("%w; record failed run: %v", err, recordErr)
			}
		}
	}()
	generateSteps := []map[string]GenerateFunction{
		{InitializePathMap: p.InitializePathMapping},
		{GenerateCertFiles: p.GenerateCertsFiles},
		{ResolvePeerIds: p.ResolvePeerIds},
		{GenerateLogYml: p.GenerateLogYml},
		{GenerateBcTemplate: p.GenerateBcTemplate},
		{GenerateBcYml: p.GenerateBcYml},
		{ModifyBcYml: p.ModifyBcYml},
		{GenerateChainMakerYml: p.GenerateChainMakerYml},
		{GenerateSDKConfig: p.GenerateSDKConfig},
		{ValidatePreparedFiles: p.ValidatePreparedFiles},
	}
	err = p.generatePrepareSteps(generateSteps)
	if err != nil {
		return fmt.Errorf("generate prepare failed %w", err)
	}
	return p.Runtime.Ready(p.peerIdList)
}

func (p *ChainMakerPrepare) InitializePathMapping() error {
	if _, ok := p.generateSteps[InitializePathMap]; ok {
		chainmakerPrepareWorkLogger.Debugf("already initialize path mapping")
		return nil
	}

	var err error
	p.Runtime, err = chainmaker_runtime.New(configs.TopConfiguration.PathConfig.ConfigGeneratePath, p.nodeCount, p.selectedConsensusType)
	if err != nil {
		return err
	}
	chainmakerPrepareWorkLogger.Infof("ChainMaker run %s: %s", p.Runtime.ID, p.Runtime.Root)
	if err = p.Runtime.InitializeDirectories(); err != nil {
		return err
	}
	paths := configs.TopConfiguration.PathConfig
	for key, source := range map[string]string{
		Resources:              paths.ResourcesPath,
		Templates:              paths.TemplatesFilePath,
		ChainMakerCryptoGenBin: filepath.Join(paths.ChainmakerCryptoGenProjectPath, "bin", "chainmaker-cryptogen"),
	} {
		p.pathMapping[key], err = filepath.Abs(source)
		if err != nil {
			return err
		}
	}
	p.pathMapping[BuildCryptoConfig] = p.Runtime.CryptoDir()
	p.pathMapping[CryptoConfigOldFileName] = "crypto_config_template.yml"
	p.pathMapping[CryptoConfigNewFileName] = filepath.Join(p.Runtime.GeneratedDir(), "crypto_config.yml")
	p.pathMapping[PKCS11OldFileName] = "pkcs11_keys.yml"
	p.pathMapping[PKCS11NewFileName] = filepath.Join(p.Runtime.GeneratedDir(), "pkcs11_keys.yml")
	p.pathMapping[FrontPartOfBCFile] = filepath.Join(p.pathMapping[Resources], "bc_template_part", "front_part_of_bc_file.txt")
	p.pathMapping[BackPartOfBCFile] = filepath.Join(p.pathMapping[Resources], "bc_template_part", "back_part_of_bc_file.txt")

	chainmakerPrepareWorkLogger.Debugf("successfully initialize path mapping")

	p.generateSteps[InitializePathMap] = struct{}{}
	return nil
}

// generateSteps 按步骤进行初始化
func (p *ChainMakerPrepare) generatePrepareSteps(generateSteps []map[string]GenerateFunction) (err error) {
	moduleNum := len(generateSteps)
	for idx, initStep := range generateSteps {
		for name, generateFunc := range initStep {
			if err = generateFunc(); err != nil {
				return fmt.Errorf("generate step [%s] failed, %w", name, err)
			}
			chainmakerPrepareWorkLogger.Infof("Generate STEP (%d/%d) => init step [%s] success)", idx+1, moduleNum, name)
		}
	}
	return
}

func (p *ChainMakerPrepare) GenerateCertsFiles() error {
	replacements := map[string]string{"count: 4": fmt.Sprintf("count: %d", p.nodeCount)}
	// cryptogen does not append a number when count == 1.
	if p.nodeCount == 1 {
		replacements["host_name: wx-org"] = "host_name: wx-org1"
	}
	if err := fsutil.CopyAndReplaceTemplate(filepath.Join(p.pathMapping[Templates], p.pathMapping[CryptoConfigOldFileName]), p.pathMapping[CryptoConfigNewFileName], replacements); err != nil {
		return err
	}
	if _, err := fileutils.CopyFile(filepath.Join(p.pathMapping[Templates], p.pathMapping[PKCS11OldFileName]), p.pathMapping[PKCS11NewFileName]); err != nil {
		return err
	}
	cmd := exec.Command(p.pathMapping[ChainMakerCryptoGenBin], "generate", "-c", p.pathMapping[CryptoConfigNewFileName], "-p", p.pathMapping[PKCS11NewFileName], "-o", p.Runtime.CryptoDir())
	cmd.Dir = p.Runtime.GeneratedDir()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("generate certificates for run %s: %w", p.Runtime.ID, err)
	}
	for i := 1; i <= p.nodeCount; i++ {
		configDir := p.nodeConfigDir(i)
		for j := 1; j <= p.nodeCount; j++ {
			org := fmt.Sprintf("wx-org%d.chainmaker.org", j)
			caDir := filepath.Join(configDir, "certs", "ca", org)
			if err := os.MkdirAll(caDir, 0700); err != nil {
				return err
			}
			if _, err := fileutils.CopyFile(filepath.Join(p.Runtime.CryptoDir(), org, "ca", "ca.crt"), filepath.Join(caDir, "ca.crt")); err != nil {
				return err
			}
		}
		for _, subdir := range []string{"node", "user"} {
			source := filepath.Join(p.Runtime.CryptoDir(), fmt.Sprintf("wx-org%d.chainmaker.org", i), subdir)
			if err := copyGeneratedTree(source, filepath.Join(configDir, "certs", subdir)); err != nil {
				return err
			}
		}
	}
	p.generateSteps[GenerateCertFiles] = struct{}{}
	return nil
}

// nodeConfigDir is used only by bounded generation loops (1..nodeCount).
func (p *ChainMakerPrepare) nodeConfigDir(id int) string {
	node, _ := p.Runtime.Node(id)
	return node.Config
}

func copyGeneratedTree(source, target string) error {
	return filepath.WalkDir(source, func(name string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, name)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0700)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected certificate file type: %s", name)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0600)
	})
}

// ResolvePeerIds 解析 peerId 列表
func (p *ChainMakerPrepare) ResolvePeerIds() error {
	if _, ok := p.generateSteps[ResolvePeerIds]; ok {
		chainmakerPrepareWorkLogger.Debugf("already resolve peer ids")
		return nil
	}

	for i := 1; i <= p.nodeCount; i++ {
		peerId, err := p.ResolvePeerId(i)
		if err != nil {
			return fmt.Errorf("failed to resolve peer id: %w", err)
		}
		if _, exists := p.PeerIdToIndexMapping[peerId]; exists {
			return fmt.Errorf("duplicate ChainMaker peer id %s", peerId)
		}
		p.peerIdList = append(p.peerIdList, peerId)
		p.PeerIdToIndexMapping[peerId] = i - 1
	}

	chainmakerPrepareWorkLogger.Debugf("successfully resolve peer ids")
	p.generateSteps[ResolvePeerIds] = struct{}{}
	return nil
}

// ResolvePeerId 进行 peerId 的解析
func (p *ChainMakerPrepare) ResolvePeerId(nodeId int) (string, error) {
	buildCryptoConfig := p.pathMapping[BuildCryptoConfig]
	peerIdFilePath := fmt.Sprintf("%s/wx-org%d.chainmaker.org/node/consensus1/consensus1.nodeid",
		buildCryptoConfig, nodeId)
	fileContent, err := os.Open(peerIdFilePath)
	if err != nil {
		return "", fmt.Errorf("open peer id file %s: %w", peerIdFilePath, err)
	}
	defer fileContent.Close()
	peerIdBytes, err := io.ReadAll(fileContent)
	if err != nil {
		return "", fmt.Errorf("read peer id file %s: %w", peerIdFilePath, err)
	}
	peerID := strings.TrimSpace(string(peerIdBytes))
	if peerID == "" {
		return "", fmt.Errorf("empty peer id in %s", peerIdFilePath)
	}
	return peerID, nil
}

// GenerateLogYml 生成 log 配置文件
func (p *ChainMakerPrepare) GenerateLogYml() error {
	logTemplateFilePath := filepath.Join(p.pathMapping[Templates], "log.tpl")
	logLevel := configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.LogLevel
	for i := 1; i <= p.nodeCount; i++ {
		targetFilePath := filepath.Join(p.nodeConfigDir(i), "log.yml")
		err := fsutil.CopyAndReplaceTemplate(logTemplateFilePath, targetFilePath, map[string]string{
			"{log_level}": logLevel,
		})
		if err != nil {
			return fmt.Errorf("cannot generate log file %w", err)
		}
	}
	chainmakerPrepareWorkLogger.Debugf("successfully generate log yml")
	return nil
}

func (p *ChainMakerPrepare) GenerateBcTemplate() error {
	if _, ok := p.generateSteps[GenerateBcTemplate]; ok {
		chainmakerPrepareWorkLogger.Debugf("already generate bc template")
		return nil
	}

	finalOutput := ""
	resourcesPath := p.Runtime.GeneratedDir()
	frontPartOfBcFile := p.pathMapping[FrontPartOfBCFile]
	backPartOfBcFile := p.pathMapping[BackPartOfBCFile]

	frontContent, err := os.ReadFile(frontPartOfBcFile)
	if err != nil {
		return fmt.Errorf("error reading front part of bc file: %w", err)
	}
	finalOutput += string(frontContent)

	consensusPartAndTrustRoots := `
# Consensus settings
consensus:
  # Consensus type
  # 0-SOLO, 1-TBFT, 3-MAXBFT, 4-RAFT, 5-DPOS, 6-ABFT
  type: {consensus_type}

  # Consensus node list
  nodes:
    # Each org has one or more consensus nodes.
    # We use p2p node id to represent nodes here.

`
	// 动态生成节点配置部分
	for i := 1; i <= p.nodeCount; i++ {
		consensusPartAndTrustRoots += fmt.Sprintf("    - org_id: \"{org%d_id}\"\n", i)
		consensusPartAndTrustRoots += fmt.Sprintf("      node_id:\n        - \"{org%d_peerid}\"\n", i)
	}

	if p.selectedConsensusType == 1 {
		chainConfig := configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams
		consensusPartAndTrustRoots += fmt.Sprintf(`
  ext_config:
    - key: TBFT_blocks_per_proposer
      value: "%d"
    - key: TBFT_propose_optimal
      value: "%t"
    - key: TBFT_propose_timeout
      value: "%ds"
    - key: TBFT_propose_timeout_optimal
      value: "%dms"
`, chainConfig.BlocksPerProposer, chainConfig.ProposeOptimal, chainConfig.TimeoutPropose, chainConfig.TimeoutProposeOptimal)
	} else {
		consensusPartAndTrustRoots += "\n  ext_config: []\n"
	}

	consensusPartAndTrustRoots += `
# Trust roots is used to specify the organizations' root certificates in permessionedWithCert mode.
# When in permessionedWithKey mode or public mode, it represents the admin users.
trust_roots:
  # org id and root file path list.

`

	// 动态生成 trust_roots 部分
	for i := 1; i <= p.nodeCount; i++ {
		consensusPartAndTrustRoots += fmt.Sprintf("  - org_id: \"{org%d_id}\"\n", i)
		consensusPartAndTrustRoots += fmt.Sprintf("    root:\n")
		consensusPartAndTrustRoots += fmt.Sprintf("      - \"../config/{org_path}/certs/ca/{org%d_id}/ca.crt\"\n", i)

	}

	finalOutput += consensusPartAndTrustRoots

	// -------------- 添加后面的部分的内容 ---------------
	backContent, err := os.ReadFile(backPartOfBcFile)
	if err != nil {
		return fmt.Errorf("error reading back part of bc file: %w", err)
	}
	finalOutput += string(backContent)
	// -------------- 添加后面的部分的内容 ---------------

	// 将生成的内容写入输出文件
	outputFilePath := filepath.Join(resourcesPath, fmt.Sprintf("bc_%d.yml", p.nodeCount))
	err = os.WriteFile(outputFilePath, []byte(finalOutput), 0644)
	if err != nil {
		return fmt.Errorf("error writing bc config file: %w", err)
	}

	chainmakerPrepareWorkLogger.Debugf("GenerateBcTemplate successfully!")

	p.generateSteps[GenerateBcTemplate] = struct{}{}
	return nil
}

func (p *ChainMakerPrepare) GenerateBcYml() error {
	if _, ok := p.generateSteps[GenerateBcYml]; ok {
		chainmakerPrepareWorkLogger.Debugf("already generate bc yml")
		return nil
	}

	for i := 1; i <= p.nodeCount; i++ {
		nodeChainConfigDir := filepath.Join(p.nodeConfigDir(i), "chainconfig")
		err := os.MkdirAll(nodeChainConfigDir, os.ModePerm)
		if err != nil {
			return fmt.Errorf("generate chain config dir %s: %w", nodeChainConfigDir, err)
		}
		sourceFilePath := filepath.Join(p.Runtime.GeneratedDir(), fmt.Sprintf("bc_%d.yml", p.nodeCount))
		targetFilePath := fmt.Sprintf("%s/bc1.yml", nodeChainConfigDir)
		_, err = fileutils.CopyFile(sourceFilePath, targetFilePath)
		if err != nil {
			return fmt.Errorf("copy bc config to %s: %w", targetFilePath, err)
		}
	}

	chainmakerPrepareWorkLogger.Debugf("GenerateBcYml successfully!")

	p.generateSteps[GenerateBcYml] = struct{}{}
	return nil
}

func (p *ChainMakerPrepare) ModifyBcYml() error {
	if _, ok := p.generateSteps[ModifyBcYml]; ok {
		chainmakerPrepareWorkLogger.Debugf("already modify bc yml")
		return nil
	}

	replaceMap := map[string]string{
		"{chain_id}":          "chain1",
		"{version}":           "\"2030200\"",
		"{consensus_type}":    fmt.Sprintf("%d", p.selectedConsensusType),
		"{block_interval}":    fmt.Sprintf("%d", configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.BlockIntervalMs),
		"{block_tx_capacity}": fmt.Sprintf("%d", configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.BlockTxCapacity),
	}

	for i := 1; i <= p.nodeCount; i++ {
		replaceMap[fmt.Sprintf("{org%d_id}", i)] = fmt.Sprintf("wx-org%d.chainmaker.org", i)
		replaceMap[fmt.Sprintf("{org%d_peerid}", i)] = fmt.Sprintf("%s", p.peerIdList[i-1])
	}

	for i := 1; i <= p.nodeCount; i++ {
		bcFilePath := filepath.Join(p.nodeConfigDir(i), "chainconfig", "bc1.yml")

		replaceMap["{org_path}"] = fmt.Sprintf("wx-org%d.chainmaker.org", i)

		err := fsutil.CopyAndReplaceTemplate(bcFilePath, bcFilePath, replaceMap)
		if err != nil {
			return fmt.Errorf("cannot copy and replace %s: %w", bcFilePath, err)
		}
	}

	chainmakerPrepareWorkLogger.Debugf("Modify BC yml successfully!")
	p.generateSteps[ModifyBcYml] = struct{}{}
	return nil
}

func (p *ChainMakerPrepare) GenerateChainMakerYml() error {
	if _, ok := p.generateSteps[GenerateChainMakerYml]; ok {
		chainmakerPrepareWorkLogger.Debugf("already generate chainmaker yml")
		return nil
	}

	p2pStartPort := configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.P2pStartPort
	rpcStartPort := configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.RpcStartPort
	vmGoRuntimePort := configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.VmGoRuntimePort
	vmGoEnginePort := configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.VmGoEnginePort
	consensusType := p.selectedConsensusType

	// 创建 peerIdList
	seedsString := "seeds:\n"
	for i := 1; i <= p.nodeCount; i++ {
		peerId := p.peerIdList[i-1]
		seedsString += fmt.Sprintf("    - \"/ip4/%s/tcp/%d/p2p/%s\"\n",
			p.ipv4Addresses[i-1],
			p2pStartPort+i-1,
			peerId)
	}

	// 利用 peerIdList 创建 seeds
	for i := 1; i <= p.nodeCount; i++ {
		templatesFilePath := p.pathMapping[Templates]
		chainMakerTemplateFilePath := filepath.Join(templatesFilePath, "chainmaker.tpl")
		targetFilePath := filepath.Join(p.nodeConfigDir(i), "chainmaker.yml")

		// 因为只有一个 chain 所以为 org_path1 和 bc1.yml
		blockChainStr := "blockchain:\n" +
			fmt.Sprintf("  - chainId: chain1\n") +
			fmt.Sprintf("    genesis: ../config/%s/chainconfig/bc1.yml\n", fmt.Sprintf("wx-org%d.chainmaker.org", i))

		err := fsutil.CopyAndReplaceTemplate(chainMakerTemplateFilePath, targetFilePath, map[string]string{
			"{net_port}":                     fmt.Sprintf("%d", p2pStartPort+i-1),
			"{rpc_port}":                     fmt.Sprintf("%d", rpcStartPort+i-1),
			"{monitor_port}":                 fmt.Sprintf("%d", monitorPort+i-1),
			"{pprof_port}":                   fmt.Sprintf("%d", pprofPort+i-1),
			"{trusted_port}":                 fmt.Sprintf("%d", trustedPort+i-1),
			"{enable_vm_go}":                 enableVmGo,
			"{dockervm_container_name}":      fmt.Sprintf("%s%d", vmGoContainerNamePrefix, i),
			"{vm_go_runtime_port}":           fmt.Sprintf("%d", vmGoRuntimePort+i-1),
			"{vm_go_engine_port}":            fmt.Sprintf("%d", vmGoEnginePort+i-1),
			"{vm_go_log_level}":              "INFO",
			"{vm_go_protocol}":               "tcp",
			"seeds:":                         seedsString,
			"blockchain:":                    blockChainStr,
			"{consensus_type}":               fmt.Sprintf("%d", consensusType),
			"{org_id}":                       fmt.Sprintf("wx-org%d.chainmaker.org", i),
			"{org_path}":                     fmt.Sprintf("wx-org%d.chainmaker.org", i),
			"{org_path1}":                    fmt.Sprintf("wx-org%d.chainmaker.org", i),
			"{node_cert_path}":               "node/consensus1/consensus1.sign",
			"{net_cert_path}":                "node/consensus1/consensus1.tls",
			"{rpc_cert_path}":                "node/consensus1/consensus1.tls",
			"listen_addr: /ip4/0.0.0.0/tcp/": fmt.Sprintf("listen_addr: /ip4/%s/tcp/", p.ipv4Addresses[i-1]), //
		})
		if err != nil {
			return fmt.Errorf("cannot generate log file %w", err)
		}
	}

	chainmakerPrepareWorkLogger.Debugf("GenerateChainMakerYml successfully!")

	p.generateSteps[GenerateChainMakerYml] = struct{}{}
	return nil
}
