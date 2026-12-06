package fisco_bcos_api

import (
	"context"
	"fmt"
	"github.com/FISCO-BCOS/go-sdk/v3/types"
	"zhanghefan123/security_topology/api/chain_api/benchmark/driver"
)

func (d *Driver) Invoke(ctx context.Context, value string) driver.Result {
	if err := ctx.Err(); err != nil {
		return driver.Result{Outcome: driver.Unknown, Error: err.Error()}
	}
	// Each worker owns its options; do not mutate shared session contexts.
	session := *d.session
	session.TransactOpts.Context = ctx
	_, _, receipt, err := session.Set(value)
	result := driver.Result{Outcome: driver.Unknown}
	if receipt != nil {
		result.TxID = receipt.TransactionHash
		if receipt.Status != types.Success {
			result.Outcome = driver.Failed
			result.Error = fmt.Sprintf("FISCO receipt status %d: %s", receipt.Status, receipt.Message)
			return result
		}
	}
	if err != nil && receipt == nil {
		result.Error = err.Error()
		return result
	}
	if receipt == nil {
		result.Error = "FISCO returned no receipt"
		return result
	}
	result.Outcome = driver.Succeeded
	return result
}
