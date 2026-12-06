// Package chainmaker_runtime owns the paths and generation record of one experiment.
// It has no dependency on global configuration or Docker.
package chainmaker_runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	fsutil "zhanghefan123/security_topology/utils/fs"
)

type NodePaths struct {
	Config string
	Data   string
	Log    string
}

type NodeRecord struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	OrgID  string `json:"org_id"`
	PeerID string `json:"peer_id"`
}

type Manifest struct {
	RunID     string            `json:"run_id"`
	CreatedAt time.Time         `json:"created_at"`
	ChainID   string            `json:"chain_id"`
	Consensus int               `json:"consensus_type"`
	Status    string            `json:"generation_status"`
	Error     string            `json:"error,omitempty"`
	Nodes     []NodeRecord      `json:"nodes"`
	SHA256    map[string]string `json:"config_sha256,omitempty"`
}

// A Run is allocated once for a new topology. Never reconstruct it from a client
// request or search for a "latest" directory: identities and data must stay paired.
type Run struct {
	ID        string
	Root      string
	NodeCount int
	manifest  Manifest
}

func New(simulationDir string, count, consensus int) (*Run, error) {
	if strings.TrimSpace(simulationDir) == "" || count < 1 {
		return nil, fmt.Errorf("simulation directory and positive ChainMaker node count required")
	}
	root, err := filepath.Abs(filepath.Join(simulationDir, "chainmaker", "runs"))
	if err != nil {
		return nil, err
	}
	for _, dir := range []string{filepath.Dir(filepath.Dir(root)), filepath.Dir(root), root} {
		if err = fsutil.MkdirReadable(dir); err != nil {
			return nil, err
		}
	}
	root, err = os.MkdirTemp(root, time.Now().UTC().Format("20060102T150405Z")+"-")
	if err != nil {
		return nil, err
	}
	if err = fsutil.MkdirReadable(root); err != nil {
		return nil, err
	}
	r := &Run{ID: filepath.Base(root), Root: root, NodeCount: count}
	r.manifest = Manifest{RunID: r.ID, CreatedAt: time.Now().UTC(), ChainID: "chain1", Consensus: consensus, Status: "generating"}
	if err = r.writeManifest(r.manifest); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Run) GeneratedDir() string { return filepath.Join(r.Root, "generated") }
func (r *Run) CryptoDir() string    { return filepath.Join(r.Root, "crypto-config") }
func (r *Run) SDKConfig() string    { return filepath.Join(r.Root, "sdk", "sdk_config.yml") }

func (r *Run) Node(id int) (NodePaths, error) {
	if r == nil || id < 1 || id > r.NodeCount {
		return NodePaths{}, fmt.Errorf("invalid ChainMaker node id %d", id)
	}
	root := filepath.Join(r.Root, "nodes", fmt.Sprintf("ChainMakerNode-%d", id))
	return NodePaths{Config: filepath.Join(root, "config"), Data: filepath.Join(root, "data"), Log: filepath.Join(root, "log")}, nil
}

func (r *Run) InitializeDirectories() error {
	dirs := []string{r.GeneratedDir(), filepath.Dir(r.SDKConfig())}
	for id := 1; id <= r.NodeCount; id++ {
		n, err := r.Node(id)
		if err != nil {
			return err
		}
		dirs = append(dirs, n.Config, n.Data, n.Log)
	}
	for _, dir := range dirs {
		if err := fsutil.MkdirReadable(dir); err != nil {
			return err
		}
	}
	return fsutil.MakeReadableTree(r.Root)
}

func (r *Run) Fail(cause error) error {
	m := r.manifest
	m.Status, m.Error = "failed", cause.Error()
	return r.writeManifest(m)
}

// Ready seals generated identities and configuration; data/log are deliberately
// excluded because ChainMaker changes them at runtime.
func (r *Run) Ready(peers []string) error {
	if len(peers) != r.NodeCount {
		return fmt.Errorf("ChainMaker peer count mismatch")
	}
	m := r.manifest
	m.Nodes = nil
	m.SHA256 = make(map[string]string)
	dirs := []string{r.GeneratedDir(), r.CryptoDir(), filepath.Dir(r.SDKConfig())}
	for id, peer := range peers {
		if strings.TrimSpace(peer) == "" {
			return fmt.Errorf("empty ChainMaker peer id")
		}
		n, err := r.Node(id + 1)
		if err != nil {
			return err
		}
		for _, dir := range []string{n.Data, n.Log} {
			entries, err := os.ReadDir(dir)
			if err != nil {
				return err
			}
			if len(entries) != 0 {
				return fmt.Errorf("new ChainMaker run contains old runtime data: %s", dir)
			}
		}
		dirs = append(dirs, n.Config)
		m.Nodes = append(m.Nodes, NodeRecord{ID: id + 1, Name: fmt.Sprintf("ChainMakerNode-%d", id+1), OrgID: fmt.Sprintf("wx-org%d.chainmaker.org", id+1), PeerID: peer})
	}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("unexpected generated file type: %s", path)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(r.Root, path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			m.SHA256[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
			return nil
		})
		if err != nil {
			return err
		}
	}
	m.Status, m.Error = "ready", ""
	return r.writeManifest(m)
}

func (r *Run) RequireReady() error {
	if r == nil {
		return fmt.Errorf("no active ChainMaker run; start a ChainMaker topology first")
	}
	data, err := os.ReadFile(filepath.Join(r.Root, "manifest.json"))
	if err != nil {
		return err
	}
	var m Manifest
	if err = json.Unmarshal(data, &m); err != nil {
		return err
	}
	if m.RunID != r.ID || m.Status != "ready" || len(m.Nodes) != r.NodeCount || len(m.SHA256) == 0 {
		return fmt.Errorf("ChainMaker run %s is not ready", r.ID)
	}
	for rel, expected := range m.SHA256 {
		clean := filepath.Clean(filepath.FromSlash(rel))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("invalid ChainMaker manifest path %q", rel)
		}
		data, err := os.ReadFile(filepath.Join(r.Root, clean))
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != expected {
			return fmt.Errorf("ChainMaker run configuration changed: %s", rel)
		}
	}
	return nil
}

func (r *Run) writeManifest(m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(r.Root, ".manifest-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), filepath.Join(r.Root, "manifest.json")); err != nil {
		return err
	}
	r.manifest = m
	// 生成成功或失败均开放本次产物；包含 cryptogen、模板复制及临时文件生成的权限。
	return fsutil.MakeReadableTree(r.Root)
}
