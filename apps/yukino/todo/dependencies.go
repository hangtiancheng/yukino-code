package todo

import (
	"errors"
	"fmt"
)

func UnresolvedDependencies(task *Task, tasks map[string]*Task) []string {
	var blockers []string
	for _, id := range task.BlockedBy {
		if other := tasks[id]; other == nil || other.Status != StatusCompleted {
			blockers = append(blockers, id)
		}
	}
	return blockers
}

func ValidateDependencies(tasks []*Task) error {
	type edge struct{ from, to string }
	byID := make(map[string]int, len(tasks))
	edges := make(map[edge]uint8, len(tasks))
	remaining := make([]int, len(tasks))
	ready := make([]int, 0, len(tasks))
	for i, t := range tasks {
		if t == nil {
			return errors.New("Invalid task")
		}
		if _, ok := byID[t.ID]; ok {
			return fmt.Errorf("Duplicate task ID: %s", t.ID)
		}
		byID[t.ID] = i
		remaining[i] = len(t.BlockedBy)
		if remaining[i] == 0 {
			ready = append(ready, i)
		}
		for dir, ids := range [2][]string{t.Blocks, t.BlockedBy} {
			for _, id := range ids {
				e := edge{t.ID, id}
				if dir == 1 {
					e = edge{id, t.ID}
				}
				bit := uint8(1 << dir)
				if edges[e]&bit != 0 {
					return fmt.Errorf("Duplicate dependencies for task #%s", t.ID)
				}
				edges[e] |= bit
			}
		}
	}
	for _, t := range tasks {
		for dir, ids := range [2][]string{t.Blocks, t.BlockedBy} {
			for _, id := range ids {
				if id == t.ID {
					return fmt.Errorf("Task #%s cannot depend on itself", id)
				}
				if _, ok := byID[id]; !ok {
					return fmt.Errorf("Unknown dependency: task #%s does not exist", id)
				}
				e := edge{t.ID, id}
				if dir == 1 {
					e = edge{id, t.ID}
				}
				if edges[e] != 3 {
					return fmt.Errorf("Inconsistent dependency between task #%s and #%s", t.ID, id)
				}
			}
		}
	}
	for i := 0; i < len(ready); i++ {
		for _, id := range tasks[ready[i]].Blocks {
			j := byID[id]
			remaining[j]--
			if remaining[j] == 0 {
				ready = append(ready, j)
			}
		}
	}
	if len(ready) != len(tasks) {
		return errors.New("Task dependencies contain a cycle")
	}
	return nil
}
