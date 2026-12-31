package todo

import (
	"strconv"
	"testing"
)

func benchmarkTasks() []*Task {
	tasks := make([]*Task, 256)
	for i := range tasks {
		tasks[i] = &Task{ID: strconv.Itoa(i), Subject: "task", Blocks: []string{"1", "2"}, Metadata: map[string]any{}}
	}
	return tasks
}
func BenchmarkCloneTasks(b *testing.B) {
	tasks := benchmarkTasks()
	for b.Loop() {
		CloneTasks(tasks)
	}
}
func TestTaskCloneIsolation(t *testing.T) {
	creator := "leader"
	input := benchmarkTasks()
	input[0].CreatedBy = &creator
	input[0].Metadata["a"] = []any{map[string]any{"x": "old"}}
	snapshot := CloneTasks(input)
	*snapshot[0].CreatedBy = "other"
	snapshot[0].Blocks[0] = "changed"
	snapshot[0].Metadata["a"].([]any)[0].(map[string]any)["x"] = "changed"
	if creator != "leader" || input[0].Blocks[0] != "1" || input[0].Metadata["a"].([]any)[0].(map[string]any)["x"] != "old" {
		t.Fatal("task snapshot leaked mutations")
	}
}
