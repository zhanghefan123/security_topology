package fabric_api

import (
	"context"
	"fmt"
	"github.com/hyperledger/fabric-gateway/pkg/client"
	"time"
	"zhanghefan123/security_topology/api/chain_api/benchmark/driver"
)

type Driver struct {
	contractName string
	contract     *client.Contract
	closeClient  func() error
	timeout      time.Duration
}

func NewDriver(timeout time.Duration, contractName string) *Driver {
	return &Driver{timeout: timeout, contractName: contractName}
}
func (d *Driver) ContractID() string {
	if d.contract != nil {
		return d.contract.ChaincodeName()
	}
	return d.contractName
}
func (d *Driver) Description() string { return "Fabric.CreateAsset (unique asset ID)" }
func (d *Driver) Prepare(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var err error
	d.contract, d.closeClient, err = OpenContract(d.timeout, d.contractName)
	if err != nil {
		return err
	}
	// Read-only readiness check; channel/chaincode installation remains explicit.
	_, err = d.contract.EvaluateWithContext(ctx, "GetAllAssets")
	if err != nil {
		return fmt.Errorf("Fabric channel/chaincode not ready: %w", err)
	}
	return nil
}
func (d *Driver) Close() error {
	if d.closeClient != nil {
		return d.closeClient()
	}
	return nil
}
func (d *Driver) Invoke(ctx context.Context, id string) driver.Result {
	result := driver.Result{Outcome: driver.Unknown}
	proposal, err := d.contract.NewProposal("CreateAsset", client.WithArguments(id, "yellow", "5", "Tom", "1300"))
	if err != nil {
		result.Outcome, result.Error = driver.Failed, err.Error()
		return result
	}
	result.TxID = proposal.TransactionID()
	tx, err := proposal.EndorseWithContext(ctx)
	if err != nil {
		result.Outcome, result.Error = driver.Failed, err.Error()
		return result
	}
	commit, err := tx.SubmitWithContext(ctx)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	status, err := commit.StatusWithContext(ctx)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if !status.Successful {
		result.Outcome, result.Error = driver.Failed, fmt.Sprintf("Fabric validation code %v", status.Code)
		return result
	}
	result.Outcome = driver.Succeeded
	return result
}

var _ driver.Driver = (*Driver)(nil)
