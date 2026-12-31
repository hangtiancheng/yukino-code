package tests_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/hangtiancheng/yukino-code/apps/yukino"
)

func TestPackageVersion(t *testing.T) {
	data, err := os.ReadFile("../../../packages/yukino/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct{ Version string }
	if err := json.Unmarshal(data, &pkg); err != nil {
		t.Fatal(err)
	}
	if got := yukino.Version(); got != pkg.Version {
		t.Fatalf("Go version %q differs from packages/yukino %q", got, pkg.Version)
	}
}
