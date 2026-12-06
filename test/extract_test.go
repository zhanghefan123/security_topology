package test

import (
	"fmt"
	"testing"

	textutil "zhanghefan123/security_topology/utils/text"
)

func TestExtract(t *testing.T) {
	index, err := textutil.NumberFromString("LirNode-1231")
	if err != nil {
		return
	}
	fmt.Printf("%d", index)
}
