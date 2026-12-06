package chainmaker_prepare

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
	"zhanghefan123/security_topology/configs"
)

// GenerateSDKConfig preserves SDK tuning from the source template but binds all
// identities and RPC endpoints to this run. The template is never overwritten.
func (p *ChainMakerPrepare) GenerateSDKConfig() error {
	data, err := os.ReadFile(filepath.Join(p.pathMapping[Resources], "client_config", "sdk_config.yml"))
	if err != nil {
		return err
	}
	var document map[string]interface{}
	if err = yaml.Unmarshal(data, &document); err != nil {
		return err
	}
	client, ok := document["chain_client"].(map[string]interface{})
	if !ok {
		return fmt.Errorf("SDK template requires chain_client")
	}
	client["chain_id"], client["org_id"] = "chain1", "wx-org1.chainmaker.org"
	identity := filepath.Join(p.Runtime.CryptoDir(), "wx-org1.chainmaker.org", "user", "client1")
	for field, filename := range map[string]string{
		"user_key_file_path":      "client1.tls.key",
		"user_crt_file_path":      "client1.tls.crt",
		"user_sign_key_file_path": "client1.sign.key",
		"user_sign_crt_file_path": "client1.sign.crt",
		"user_enc_key_file_path":  "client1.tls.enc.key",
		"user_enc_crt_file_path":  "client1.tls.enc.crt",
	} {
		path := filepath.Join(identity, filename)
		_, statErr := os.Stat(path)
		optional := field == "user_enc_key_file_path" || field == "user_enc_crt_file_path"
		if optional && os.IsNotExist(statErr) {
			delete(client, field)
			continue
		}
		if statErr != nil {
			return fmt.Errorf("SDK identity %s: %w", field, statErr)
		}
		client[field] = path
	}
	_, encKey := client["user_enc_key_file_path"]
	_, encCert := client["user_enc_crt_file_path"]
	if encKey != encCert {
		return fmt.Errorf("incomplete SDK encryption certificate pair")
	}
	templateNodes, ok := client["nodes"].([]interface{})
	if !ok || len(templateNodes) == 0 {
		return fmt.Errorf("SDK template requires a node")
	}
	templateNode, ok := templateNodes[0].(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid SDK template node")
	}
	nodes := make([]map[string]interface{}, 0, p.nodeCount)
	rpcStart := configs.TopConfiguration.StartTopologyParams.BlockChainParams.ChainMakerParams.RpcStartPort
	for id := 1; id <= p.nodeCount; id++ {
		entry := make(map[string]interface{}, len(templateNode))
		for key, value := range templateNode {
			entry[key] = value
		}
		entry["node_addr"] = fmt.Sprintf("127.0.0.1:%d", rpcStart+id-1)
		entry["trust_root_paths"] = []string{filepath.Join(p.Runtime.CryptoDir(), fmt.Sprintf("wx-org%d.chainmaker.org", id), "ca")}
		nodes = append(nodes, entry)
	}
	client["nodes"] = nodes
	data, err = yaml.Marshal(document)
	if err != nil {
		return err
	}
	return os.WriteFile(p.Runtime.SDKConfig(), data, 0600)
}
