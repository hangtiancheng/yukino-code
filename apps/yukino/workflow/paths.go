package workflow

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func ContainsPath(base, target string) bool {
	if !filepath.IsAbs(target) {
		target = filepath.Join(base, target)
	}
	return utils.IsPathWithin(base, target)
}

func readScript(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, js_vm.MaxSource+1))
	if err != nil {
		return "", err
	}
	if len(data) > js_vm.MaxSource {
		return "", errors.New("Workflow source limit exceeded")
	}
	return string(data), nil
}

func resolveScript(cwd, name string, extraRoots ...string) (string, error) {
	path := name
	if !filepath.IsAbs(name) {
		path = filepath.Join(cwd, name)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	for _, root := range append([]string{cwd}, extraRoots...) {
		base, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		base, err = filepath.EvalSymlinks(base)
		if err == nil && ContainsPath(base, path) {
			return readScript(path)
		}
	}
	return "", errors.New("Workflow scriptPath is outside the project and workflow storage")
}

func SanitizeWorkflowName(name string) string {
	if name == "" {
		return ""
	}
	if strings.ContainsAny(name, "/\\") {
		return ""
	}
	if strings.ContainsRune(name, 0) {
		return ""
	}
	if name == "." || name == ".." {
		return ""
	}
	return name
}
