package controller

import "context"

// Worker is the common running lifecycle. Protocol-specific preparation stays
// with each controller (SRv6 prepares synchronously; LiR retries in Run).
// Notify must be non-blocking with respect to topology access and network I/O:
// entities call it while holding their topology lock.
type Worker interface {
	Notify()
	Run(context.Context)
}

func NotifyAll(workers []Worker) {
	for _, worker := range workers {
		worker.Notify()
	}
}
