package commands

import (
	"database/sql"
	"reflect"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func TestCommandUsageStableTiesAndSliceLimit(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := storage.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO command_usage VALUES(json_quote('z'),1,0),(json_quote('a'),1,0),(json_quote('b'),1,0)")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tracker := CommandUsageTracker{}
	for _, test := range []struct {
		limit int
		want  []string
	}{{2, []string{"z", "a"}}, {-1, []string{"z", "a"}}, {0, []string{}}} {
		got, err := tracker.GetRecentlyUsed(test.limit)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Fatalf("limit %d: %v %v", test.limit, got, err)
		}
	}
	if got, err := tracker.GetRecentlyUsed(); err != nil || !reflect.DeepEqual(got, []string{"z", "a", "b"}) {
		t.Fatalf("default limit: %v %v", got, err)
	}
	if score, err := tracker.GetScore("z"); err != nil || score != 0.1 {
		t.Fatalf("score %f %v", score, err)
	}
}
