package test

import (
	"fmt"
	"math/rand"
	"sync"
	"testing"
	"time"

	"zhanghefan123/security_topology/utils/terminal"
)

func TestProgressBar(t *testing.T) {
	progressBar := terminal.NewProgressBar(100, "test")
	waitGroup := sync.WaitGroup{}
	waitGroup.Add(100)
	for i := 0; i < 100; i++ {
		go func() {
			time.Sleep(time.Duration(rand.Intn(1000)) * time.Millisecond)
			terminal.Add(progressBar, 1)
			waitGroup.Done()
		}()
	}
	waitGroup.Wait()
	fmt.Println("\ntest")
}
