package chainmaker_api

import (
	"chainmaker.org/chainmaker/pb-go/v2/common"
	sdk "chainmaker.org/chainmaker/sdk-go/v2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"time"
	"zhanghefan123/security_topology/api/chain_api/benchmark/driver"
	"zhanghefan123/security_topology/api/chain_api/chainmaker_api/implementations"
)

type Driver struct {
	contract string
	client   *sdk.ChainClient
	timeout  int
	reuse    bool
}

func NewDriver(id string, timeout int, contract string) *Driver {
	reuse := contract != ""
	if !reuse {
		contract = "fact" + id
	}
	return &Driver{contract: contract, timeout: timeout, reuse: reuse}
}
func (d *Driver) ContractID() string  { return d.contract }
func (d *Driver) Description() string { return "fact.save (unique file hash)" }
func (d *Driver) Prepare(ctx context.Context) error {
	cfg, err := implementations.NewClientConfiguration(d.contract)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	cfg.Timeout = int64(d.timeout)
	d.client, err = implementations.CreateChainMakerClient(cfg)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.reuse {
		contract, err := d.client.GetContractInfo(d.contract)
		if err != nil {
			return err
		}
		if contract == nil {
			return fmt.Errorf("ChainMaker contract %s not found", d.contract)
		}
		return nil
	}
	return implementations.CreateUpgradeUserContract(d.client, cfg, implementations.CreateContractOp)
}
func (d *Driver) Close() error {
	if d.client != nil {
		return d.client.Stop()
	}
	return nil
}
func (d *Driver) Invoke(ctx context.Context, id string) driver.Result {
	hash := sha256.Sum256([]byte(id))
	txID := hex.EncodeToString(hash[:])
	result := driver.Result{TxID: txID, Outcome: driver.Unknown}
	if err := ctx.Err(); err != nil {
		result.Error = err.Error()
		return result
	}
	// The configured SDK result dispatcher waits for confirmation with a
	// seconds timeout. It has no per-call context; keep the worker occupied
	// until the actual SDK call returns, even if our deadline expires first.
	seconds := int64(d.timeout)
	if deadline, ok := ctx.Deadline(); ok {
		seconds = int64(math.Max(1, math.Ceil(time.Until(deadline).Seconds())))
	}
	kvs := []*common.KeyValuePair{
		{Key: "time", Value: []byte(fmt.Sprint(time.Now().Unix()))},
		{Key: "file_hash", Value: []byte(id)},
		{Key: "file_name", Value: []byte("file_" + id)},
	}
	resp, err := d.client.InvokeContract(d.contract, "save", txID, kvs, seconds, true)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if resp == nil {
		result.Error = "ChainMaker returned no response"
		return result
	}
	if resp.TxId != "" {
		result.TxID = resp.TxId
	}
	if resp.Code == common.TxStatusCode_SUCCESS && resp.ContractResult == nil {
		result.Error = "ChainMaker returned acceptance without a contract result"
		return result
	}
	if err := implementations.CheckProposalRequestResp(resp, true); err != nil {
		result.Outcome, result.Error = driver.Failed, err.Error()
		return result
	}
	result.Outcome = driver.Succeeded
	return result
}

var _ driver.Driver = (*Driver)(nil)
