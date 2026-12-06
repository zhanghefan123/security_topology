package fisco_bcos_api

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"github.com/FISCO-BCOS/go-sdk/v3/client"
	"github.com/FISCO-BCOS/go-sdk/v3/types"
	"github.com/ethereum/go-ethereum/common"
	"os"
	"path/filepath"
	"strings"
	"zhanghefan123/security_topology/api/chain_api/benchmark/driver"
	"zhanghefan123/security_topology/api/chain_api/fisco_bcos_api/hello"
)

type Driver struct {
	contractAddress string
	examplePath     string
	port, nodeID    int
	client          *client.Client
	session         *hello.HelloWorldSession
}

func NewDriver(examplePath string, port, nodeID int, contract string) *Driver {
	return &Driver{examplePath: examplePath, port: port, nodeID: nodeID, contractAddress: contract}
}
func (d *Driver) ContractID() string  { return d.contractAddress }
func (d *Driver) Description() string { return "HelloWorld.set (shared value)" }

func (d *Driver) Prepare(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Use the generated node genesis rather than a second hard-coded group ID.
	genesis := filepath.Join(d.examplePath, "nodes/127.0.0.1", fmt.Sprintf("node%d", d.nodeID-1), "config.genesis")
	group, err := readGroupID(genesis)
	if err != nil {
		return err
	}
	privateKey, _ := hex.DecodeString("145e247e170ba3afd6ae97e88f00dbc976c2345d511b0f6713355d19d8b80b58")
	certs := filepath.Join(d.examplePath, "nodes/127.0.0.1/sdk")
	cfg := &client.Config{IsSMCrypto: false, GroupID: group, PrivateKey: privateKey,
		Host: "127.0.0.1", Port: d.port,
		TLSCaFile: filepath.Join(certs, "ca.crt"), TLSKeyFile: filepath.Join(certs, "sdk.key"), TLSCertFile: filepath.Join(certs, "sdk.crt")}
	d.client, err = client.DialContext(ctx, cfg)
	if err != nil {
		return fmt.Errorf("connect FISCO node %d on port %d: %w", d.nodeID, d.port, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	auth := *d.client.GetTransactOpts()
	auth.Context = ctx
	var contract *hello.HelloWorld
	if d.contractAddress != "" {
		if !common.IsHexAddress(d.contractAddress) {
			return fmt.Errorf("invalid FISCO contract address")
		}
		contract, err = hello.NewHelloWorld(common.HexToAddress(d.contractAddress), d.client)
		if err != nil {
			return err
		}
	} else {
		address, receipt, deployed, deployErr := hello.DeployHelloWorld(&auth, d.client, "HelloWorld deployment 1.0")
		if deployErr != nil {
			return fmt.Errorf("deploy HelloWorld: %w", deployErr)
		}
		if receipt == nil || receipt.Status != types.Success {
			return fmt.Errorf("HelloWorld deployment did not return a successful receipt")
		}
		d.contractAddress, contract = address.Hex(), deployed
	}
	call := *d.client.GetCallOpts()
	call.Context = ctx
	if _, err := contract.Version(&call); err != nil {
		return fmt.Errorf("read HelloWorld version: %w", err)
	}
	d.session = &hello.HelloWorldSession{Contract: contract, CallOpts: call, TransactOpts: auth}
	return nil
}

func (d *Driver) Close() error {
	if d.client != nil {
		d.client.Close()
	}
	return nil
}

func readGroupID(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	section := ""
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		if section != "[chain]" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "group_id" {
			value = strings.TrimSpace(strings.SplitN(value, ";", 2)[0])
			if value != "" {
				return value, nil
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("missing chain.group_id in %s", path)
}

var _ driver.Driver = (*Driver)(nil)
