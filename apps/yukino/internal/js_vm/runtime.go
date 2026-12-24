package js_vm

import (
	"context"
	"time"
)

const (
	Timeout    = 5 * time.Minute
	MaxSource  = 1 << 20
	MaxPending = 64
	MaxCalls   = 1000
	// JobsPerBatch bounds microtask pumping between host event-loop turns,
	// matching the TS worker's jobsPerBatch.
	JobsPerBatch = 50
)

type Lane chan struct{}

func (l Lane) Acquire(ctx context.Context) error {
	select {
	case l <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (l Lane) Release() { <-l }

// InterruptOnCancel interrupts the VM when ctx is cancelled. The returned
// function stops the cancellation hook.
func InterruptOnCancel(ctx context.Context, vm *VM) func() bool {
	return context.AfterFunc(ctx, func() { vm.Interrupt() })
}
