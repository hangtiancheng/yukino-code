package skills

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/hangtiancheng/yukino-code/apps/yukino/storage"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

func yukinoSkillsDir() string {
	return storage.YukinoPath(SkillsDirName)
}

type catalogEntry struct {
	managed     bool
	skill       Skill
	filePath    string
	loadedMtime int64
}

type dirMtime struct {
	set   bool
	mtime int64
}

// Catalog is the internal skill storage with the source file path and the file
// mtime recorded at load time, both used for hot reloading.
type Catalog struct {
	mu          sync.RWMutex
	options     CatalogOptions
	entries     map[string]*catalogEntry
	order       []string
	cwd         string
	dirModTimes map[string]dirMtime
}

func NewCatalog() *Catalog {
	return &Catalog{entries: map[string]*catalogEntry{}, dirModTimes: map[string]dirMtime{}}
}

func LoadCatalog(cwd string) *Catalog {
	catalog := NewCatalog()
	catalog.Load(cwd)
	return catalog
}

type CatalogOptions struct {
	ProjectPaths, AdditionalPaths, Disabled []string
	ProjectFileDigests                      map[string]string
}

func (c *Catalog) Load(cwd string) { c.Configure(cwd, CatalogOptions{}) }

func (c *Catalog) Configure(cwd string, options CatalogOptions) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cwd = cwd
	c.options = CatalogOptions{ProjectPaths: slices.Clone(options.ProjectPaths), AdditionalPaths: slices.Clone(options.AdditionalPaths), Disabled: slices.Clone(options.Disabled), ProjectFileDigests: maps.Clone(options.ProjectFileDigests)}
	c.load()
}

func (c *Catalog) load() {
	c.entries = map[string]*catalogEntry{}
	c.order = nil
	c.dirModTimes = map[string]dirMtime{}
	for _, dir := range c.skillDirPaths() {
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		c.scanDirectory(dir, map[string]bool{}, c.options.ProjectFileDigests != nil && slices.Contains(c.options.ProjectPaths, dir))
	}
	for name, entry := range c.entries {
		for _, disabled := range c.options.Disabled {
			if disabled == name || disabled == entry.filePath || disabled == entry.skill.SourceDir {
				delete(c.entries, name)
				break
			}
		}
	}
	c.snapshotDirModTimes()
}

// NeedsReload reports whether a watched directory mtime changed (a skill
// directory or an entry inside one was added or removed).
func (c *Catalog) NeedsReload() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for dir, recorded := range c.dirModTimes {
		info, err := os.Stat(dir)
		if err != nil {
			if recorded.set {
				return true
			}
			continue
		}
		if !recorded.set || info.ModTime().UnixNano() != recorded.mtime {
			return true
		}
	}
	return false
}

func (c *Catalog) Reload() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
}

func (c *Catalog) snapshotDirModTimes() {
	dirs := map[string]bool{}
	for _, dir := range c.skillDirPaths() {
		dirs[dir] = true
	}
	for dir := range c.dirModTimes {
		dirs[dir] = true
	}
	for dir := range dirs {
		if info, err := os.Stat(dir); err == nil {
			c.dirModTimes[dir] = dirMtime{set: true, mtime: info.ModTime().UnixNano()}
		} else {
			c.dirModTimes[dir] = dirMtime{}
		}
	}
}

func (c *Catalog) skillDirPaths() []string {
	var dirs []string
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, SkillsAgentsDirName, SkillsDirName))
	}
	dirs = append(dirs, yukinoSkillsDir())
	dirs = append(dirs, c.options.AdditionalPaths...)
	if c.options.ProjectPaths != nil {
		dirs = append(dirs, c.options.ProjectPaths...)
	} else if c.cwd != "" {
		for _, dir := range utils.ProjectAncestorDirs(c.cwd) {
			dirs = append(dirs, filepath.Join(dir, SkillsAgentsDirName, SkillsDirName))
		}
	}
	return dirs
}

func (c *Catalog) scanDirectory(dir string, visited map[string]bool, managed bool) {
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		log.Error(map[string]any{"err": err}, "skills operation failed")
		return
	}
	if visited[canonical] || managed && canonical != dir {
		return
	}
	visited[canonical] = true
	info, err := os.Stat(dir)
	if err != nil {
		log.Error(map[string]any{"err": err}, "skills operation failed")
		return
	}
	c.dirModTimes[dir] = dirMtime{set: true, mtime: info.ModTime().UnixNano()}
	skillFile := filepath.Join(dir, SkillFileName)
	stat := os.Stat
	if managed {
		stat = os.Lstat
	}
	if info, err := stat(skillFile); err == nil && info.Mode().IsRegular() {
		c.loadSkill(skillFile, dir, managed)
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Error(map[string]any{"err": err}, "skills operation failed")
		return
	}

	for _, entry := range entries {
		fullPath := filepath.Join(dir, entry.Name())
		_, hasSkill := stat(filepath.Join(fullPath, SkillFileName))
		if (entry.Name()[0] == '.' || entry.Name() == "node_modules") && hasSkill != nil {
			continue
		}
		info, err := stat(fullPath)
		if err != nil {
			// A broken symlink or a concurrently removed entry must not hide
			// other skills.
			log.Error(map[string]any{"err": err}, "skills operation failed")
			continue
		}
		if info.IsDir() {
			c.scanDirectory(fullPath, visited, managed)
		}
	}
}

func (c *Catalog) statMtime(filePath string) int64 {
	info, err := os.Stat(filePath)
	if err != nil {
		log.Error(map[string]any{"err": err}, "skills operation failed")
		return 0
	}
	return info.ModTime().UnixNano()
}

func (c *Catalog) readSkill(path string, managed bool) (Skill, bool) {
	if managed {
		canonical, err := filepath.EvalSymlinks(path)
		if err != nil || canonical != path {
			return Skill{}, false
		}
		if _, ok := c.options.ProjectFileDigests[path]; !ok {
			return Skill{}, false
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, false
	}
	if managed && c.options.ProjectFileDigests[path] != fmt.Sprintf("%x", sha256.Sum256(data)) {
		return Skill{}, false
	}
	skill, _, ok := ParseSkillFile(string(data))
	return skill, ok
}

func (c *Catalog) loadSkill(filePath, sourceDir string, managed bool) {
	// Stat before reading so the cached stamp never claims a version newer
	// than the body we hold; re-stat after the read so a mid-read change
	// forces a reload on next access.
	mtimeBefore := c.statMtime(filePath)
	skill, ok := c.readSkill(filePath, managed)
	if !ok {
		return
	}
	mtimeAfter := c.statMtime(filePath)
	if mtimeBefore != mtimeAfter {
		log.Debug(map[string]any{"filePath": filePath}, "skill file changed during load; will reload on next access")
	}
	skill.SourceDir = sourceDir
	if _, exists := c.entries[skill.Meta.Name]; !exists {
		c.order = append(c.order, skill.Meta.Name)
	}
	c.entries[skill.Meta.Name] = &catalogEntry{managed: managed, skill: skill, filePath: filePath, loadedMtime: mtimeBefore}
}

func (c *Catalog) List() []SkillMeta {
	c.mu.RLock()
	defer c.mu.RUnlock()
	metas := make([]SkillMeta, 0, len(c.order))
	for _, name := range c.order {
		if entry, ok := c.entries[name]; ok {
			metas = append(metas, entry.skill.Meta)
		}
	}
	return metas
}

// Get returns a skill with hot reload support: the file is re-read only when
// its mtime shows it has been modified, and a failed parse retains the cached
// body.
func (c *Catalog) Get(name string) *Skill {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[name]
	if !ok {
		return nil
	}
	if entry.filePath != "" && entry.loadedMtime > 0 {
		info, err := os.Stat(entry.filePath)
		if err != nil {
			log.Error(map[string]any{"err": err}, "skills operation failed")
			return new(entry.skill)
		}
		currentMtime := info.ModTime().UnixNano()
		if currentMtime != entry.loadedMtime {
			parsed, ok := c.readSkill(entry.filePath, entry.managed)
			if ok {
				if parsed.Meta.Name != name {
					c.load()
					if renamed, ok := c.entries[name]; ok {
						return new(renamed.skill)
					}
					return nil
				}
				parsed.SourceDir = entry.skill.SourceDir
				entry.skill = parsed
				entry.loadedMtime = currentMtime
			}
		}
	}
	return new(entry.skill)
}

func (c *Catalog) Has(name string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.entries[name]
	return ok
}
