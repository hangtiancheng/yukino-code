package parallel

import (
	"sync/atomic"
	"testing"
)

func TestBoundedWorkersJoinExactlyOnce(t *testing.T) {
	for _, count := range []int{0, 1, 2, 999} {
		seen := make([]atomic.Int32, count)
		var active atomic.Int32
		For(count, func(i int) {
			if active.Add(1) > 8 {
				t.Error("worker cap exceeded")
			}
			seen[i].Add(1)
			active.Add(-1)
		})
		for i := range seen {
			if seen[i].Load() != 1 {
				t.Fatal(i)
			}
		}
		if active.Load() != 0 {
			t.Fatal("worker not joined")
		}
	}
}
