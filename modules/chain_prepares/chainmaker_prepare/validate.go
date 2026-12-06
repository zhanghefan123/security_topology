package chainmaker_prepare

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var unresolvedTemplate = regexp.MustCompile(`\{[a-zA-Z_][a-zA-Z0-9_]*\}`)

// Validate before publishing "ready" so no container or SDK uses a partial run.
func (p *ChainMakerPrepare) ValidatePreparedFiles() error {
	for id := 1; id <= p.nodeCount; id++ {
		config := p.nodeConfigDir(id)
		for _, name := range []string{"chainmaker.yml", "log.yml", "chainconfig/bc1.yml"} {
			path := filepath.Join(config, filepath.FromSlash(name))
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			// Templates include commented examples for unused chains (org_path2,
			// etc.). Only active YAML must have its placeholders resolved.
			for _, line := range strings.Split(string(data), "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "#") && unresolvedTemplate.MatchString(line) {
					return fmt.Errorf("unresolved template placeholder in %s", path)
				}
			}
			var document map[string]interface{}
			if err = yaml.Unmarshal(data, &document); err != nil {
				return fmt.Errorf("invalid YAML %s: %w", path, err)
			}
			if name == "chainconfig/bc1.yml" {
				var genesis struct {
					ChainID   string `yaml:"chain_id"`
					Consensus struct {
						Type  int `yaml:"type"`
						Nodes []struct {
							OrgID  string   `yaml:"org_id"`
							NodeID []string `yaml:"node_id"`
						} `yaml:"nodes"`
					} `yaml:"consensus"`
				}
				if err = yaml.Unmarshal(data, &genesis); err != nil {
					return err
				}
				if genesis.ChainID != "chain1" || genesis.Consensus.Type != p.selectedConsensusType || len(genesis.Consensus.Nodes) != p.nodeCount {
					return fmt.Errorf("genesis does not match run in %s", path)
				}
				for index, node := range genesis.Consensus.Nodes {
					if node.OrgID != fmt.Sprintf("wx-org%d.chainmaker.org", index+1) || len(node.NodeID) != 1 || node.NodeID[0] != p.peerIdList[index] {
						return fmt.Errorf("genesis identities do not match run in %s", path)
					}
				}
			}
		}
		org := fmt.Sprintf("wx-org%d.chainmaker.org", id)
		for _, name := range []string{"consensus1.sign.key", "consensus1.sign.crt", "consensus1.tls.key", "consensus1.tls.crt"} {
			if err := requireNonemptyFile(filepath.Join(config, "certs", "node", "consensus1", name)); err != nil {
				return err
			}
		}
		for _, name := range []string{"admin1.sign.key", "admin1.sign.crt"} {
			if err := requireNonemptyFile(filepath.Join(p.Runtime.CryptoDir(), org, "user", "admin1", name)); err != nil {
				return err
			}
		}
		for peer := 1; peer <= p.nodeCount; peer++ {
			if err := requireNonemptyFile(filepath.Join(config, "certs", "ca", fmt.Sprintf("wx-org%d.chainmaker.org", peer), "ca.crt")); err != nil {
				return err
			}
		}
	}
	return requireNonemptyFile(p.Runtime.SDKConfig())
}

func requireNonemptyFile(path string) error {
	stat, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() || stat.Size() == 0 {
		return fmt.Errorf("missing or empty generated file %s", path)
	}
	return nil
}
