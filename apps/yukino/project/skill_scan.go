package project

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func hasSkillFile(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, "SKILL.md"))
	return err == nil && info.Mode().IsRegular()
}

func resolveSkillLink(cwd, path string) (string, error) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", nil
	}
	info, err := os.Lstat(target)
	if err != nil || !info.IsDir() || !utils.IsPathWithin(cwd, target) || !hasSkillFile(target) {
		return "", nil
	}
	return target, nil
}

func trackedSkillDirs(cwd, target string) map[string]bool {
	dirs := map[string]bool{}
	rel, err := filepath.Rel(cwd, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return dirs
	}
	if _, err := os.Lstat(filepath.Join(cwd, ".git")); err != nil {
		return dirs
	}
	ctx, cancel := context.WithTimeout(context.Background(), SkillGitQueryTimeoutMS*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", cwd, "ls-files", "-z", "--cached", "--", rel).Output()
	if err != nil {
		return dirs
	}
	for _, file := range strings.Split(string(out), "\x00") {
		if file == "" {
			continue
		}
		dir := filepath.Dir(filepath.Join(cwd, filepath.FromSlash(file)))
		for utils.IsPathWithin(target, dir) {
			dirs[dir] = true
			if dir == target {
				break
			}
			dir = filepath.Dir(dir)
		}
	}
	return dirs
}

// LinkedSkillScan reports the untracked depth for a child directory; ok=false
// skips the child entirely.
type LinkedSkillScan func(parent, child string, untrackedDepth int) (depth int, ok bool)

func createLinkedSkillScan(cwd, target string) LinkedSkillScan {
	tracked := trackedSkillDirs(cwd, target)
	return func(parent, child string, untrackedDepth int) (int, bool) {
		if rel, err := filepath.Rel(cwd, parent); err == nil {
			for _, segment := range strings.Split(rel, string(filepath.Separator)) {
				if segment == ".agents" {
					return 0, true
				}
			}
		}
		depth := untrackedDepth
		if tracked[parent] {
			depth = 0
		}
		if depth >= MaxUntrackedSkillDepth && !tracked[child] {
			return 0, false
		}
		return depth + 1, true
	}
}
