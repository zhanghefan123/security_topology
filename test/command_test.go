package test

import (
	"testing"

	"zhanghefan123/security_topology/utils/process"
)

func TestExecuteCommand(t *testing.T) {
	err := process.Command("pwd", []string{})
	if err != nil {
		t.Error(err)
	}
}
