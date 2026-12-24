package todo

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func dependencyGraph(n int, wide bool) []*Task {
	tasks := make([]*Task, n)
	for i := range tasks {
		node := &Task{ID: strconv.Itoa(i)}
		tasks[i] = node
		if i > 0 {
			parent := tasks[i-1]
			if wide {
				parent = tasks[0]
			}
			parent.Blocks = append(parent.Blocks, node.ID)
			node.BlockedBy = []string{parent.ID}
		}
	}
	return tasks
}

func TestTaskDependencies(t *testing.T) {
	tasks := dependencyGraph(30000, false)
	if err := ValidateDependencies(tasks); err != nil || !slices.Equal(tasks[1].BlockedBy, []string{"0"}) {
		t.Fatal(err)
	}
	tasks[0].BlockedBy = []string{tasks[len(tasks)-1].ID}
	tasks[len(tasks)-1].Blocks = []string{"0"}
	if err := ValidateDependencies(tasks); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatal(err)
	}
	wide := dependencyGraph(4000, true)
	if err := ValidateDependencies(wide); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		edges []string
		want  string
	}{
		{[]string{"0", "0"}, "Duplicate dependencies"}, {[]string{"0", "missing"}, "Unknown dependency"}, {nil, "Inconsistent dependency"},
	} {
		wide[1].BlockedBy = test.edges
		if err := ValidateDependencies(wide); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatal(err)
		}
	}
	if got := UnresolvedDependencies(&Task{BlockedBy: []string{"1", "2", "3"}}, map[string]*Task{"1": {Status: StatusCompleted}, "2": {Status: StatusPending}}); !slices.Equal(got, []string{"2", "3"}) {
		t.Fatal(got)
	}
}

func BenchmarkDependencies(b *testing.B) {
	for _, wide := range []bool{true, false} {
		b.Run(map[bool]string{true: "wide", false: "deep"}[wide], func(b *testing.B) {
			tasks := dependencyGraph(10000, wide)
			for b.Loop() {
				if err := ValidateDependencies(tasks); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
