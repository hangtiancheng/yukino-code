package parallel

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// For runs independent items with bounded concurrency and joins all workers.
func For(count int, run func(int)) {
	ForLimit(count, 8, run)
}

func ForLimit(count, limit int, run func(int)) {
	workers := min(count, max(2, runtime.GOMAXPROCS(0)), limit)
	if workers <= 1 {
		for i := range count {
			run(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= count {
					return
				}
				run(i)
			}
		})
	}
	wg.Wait()
}
