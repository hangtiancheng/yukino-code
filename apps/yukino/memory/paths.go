package memory

import (
	"path/filepath"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
)

func GetAutoMemPath(projectRoot string) string {
	dir, err := storage.ProjectPath(projectRoot, MemoryDirName)
	if err != nil {
		return ""
	}
	return dir
}

func GetUserAutoMemPath() string {
	return storage.YukinoPath(MemoryDirName)
}

func IsAutoMemPath(absolutePath, projectRoot string) bool {
	abs := filepath.Clean(absolutePath)
	for _, dir := range []string{GetAutoMemPath(projectRoot), GetUserAutoMemPath()} {
		if dir == "" {
			continue
		}
		if abs == filepath.Clean(dir) || strings.HasPrefix(abs, filepath.Clean(dir)+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
