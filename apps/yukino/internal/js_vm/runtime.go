package js_vm

import (
	"context"
	"time"
)

const Timeout = timeoutMS * time.Millisecond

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
