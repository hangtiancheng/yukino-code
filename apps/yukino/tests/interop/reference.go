package interop

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func Require(t *testing.T) {
	t.Helper()
	if os.Getenv("YUKINO_TS_INTEROP") != "1" {
		t.Skip("run make check with workspace dependencies installed")
	}
}

// Run preserves the caller's working directory so both runtimes see the same project.
func Run(t *testing.T, script string, result any, args ...string) {
	t.Helper()
	Require(t)
	cmd := exec.CommandContext(t.Context(), "node", append([]string{"--import", "tsx", script}, args...)...)
	tsconfig := filepath.Join(filepath.Dir(script), "../../../packages/yukino/tsconfig.json")
	cmd.Env = append(cmd.Environ(), "TSX_TSCONFIG_PATH="+tsconfig)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", script, err)
	}
	if result != nil {
		if err := json.Unmarshal(data, result); err != nil {
			t.Fatalf("%s: %v", script, err)
		}
	}
}
