// Package driver defines the contract between benchmark tasks and blockchain SDK adapters.
package driver

import "context"

type Outcome string

const (
	Succeeded Outcome = "succeeded"
	Failed    Outcome = "failed"
	Unknown   Outcome = "unknown"
)

type Result struct {
	TxID    string
	Outcome Outcome
	Error   string
}

// Close is called only after Prepare and every Invoke have actually returned.
// Drivers return Unknown if submission or commit cannot be determined.
type Driver interface {
	Prepare(context.Context) error
	Invoke(context.Context, string) Result
	Close() error
	Description() string
	ContractID() string
}
