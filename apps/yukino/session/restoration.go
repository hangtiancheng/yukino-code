package session

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"syscall"

	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type CopyConfirmation struct {
	SourceSessionID string  `json:"sourceSessionId"`
	SourceCwd       string  `json:"sourceCwd"`
	SourceRevision  int     `json:"sourceRevision"`
	SourceLeafID    *string `json:"sourceLeafId"`
	Destination     string  `json:"destination"`
}

type RestorationOptions struct {
	Destination  string
	Copy         bool
	Confirmation *CopyConfirmation
}

type RestorationInspection struct {
	SourceSessionID  string
	SourceCwd        string
	SourceRevision   int
	SourceLeafID     *string
	SourceMissing    bool
	Destination      string
	CopyConfirmation *CopyConfirmation
}

type PreparedRestoration struct {
	RestorationInspection
	Copy    bool
	manager *Manager
	options RestorationOptions
}

func existingDirectory(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", errors.New("Restoration destination must be an explicit absolute directory")
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(canonical)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("Restoration destination must be an existing directory")
	}
	return canonical, nil
}

func sourceDirectoryMissing(cwd string) (bool, error) {
	canonical, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
			return true, nil
		}
		return false, err
	}
	if canonical != cwd {
		return false, errors.New("Session source directory no longer has its canonical identity")
	}
	info, err := os.Stat(canonical)
	if err != nil {
		if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
			return true, nil
		}
		return false, err
	}
	return !info.IsDir(), nil
}

func InspectRestoration(m *Manager, destination string) (*RestorationInspection, error) {
	if err := m.Refresh(); err != nil {
		return nil, err
	}
	revision := m.doc.Revision
	var leaf *string
	if m.doc.LeafID != "" {
		l := m.doc.LeafID
		leaf = &l
	}
	missing, err := sourceDirectoryMissing(m.Cwd)
	if err != nil {
		return nil, err
	}
	dest := ""
	if destination == "" {
		if !missing {
			dest = m.Cwd
		}
	} else {
		dest, err = existingDirectory(destination)
		if err != nil {
			return nil, err
		}
	}
	if err := m.Refresh(); err != nil {
		return nil, err
	}
	if m.doc.Revision != revision {
		return nil, &ConflictError{Expected: revision, Actual: m.doc.Revision}
	}
	inspection := &RestorationInspection{
		SourceSessionID: m.ID,
		SourceCwd:       m.Cwd,
		SourceRevision:  revision,
		SourceLeafID:    leaf,
		SourceMissing:   missing,
		Destination:     dest,
	}
	if dest != "" {
		inspection.CopyConfirmation = &CopyConfirmation{
			SourceSessionID: m.ID,
			SourceCwd:       m.Cwd,
			SourceRevision:  revision,
			SourceLeafID:    leaf,
			Destination:     dest,
		}
	}
	return inspection, nil
}

func PrepareRestoration(m *Manager, currentCwd string, opts RestorationOptions) (*PreparedRestoration, error) {
	canonicalCurrent, err := utils.CanonicalPath(currentCwd, 0)
	if err != nil {
		return nil, err
	}
	inspection, err := InspectRestoration(m, opts.Destination)
	if err != nil {
		return nil, err
	}
	copy := opts.Copy || opts.Confirmation != nil
	if (m.Cwd != canonicalCurrent || copy || inspection.SourceMissing) && opts.Destination == "" {
		return nil, errors.New("Cross-project restoration or copy requires an explicit destination")
	}
	if inspection.SourceMissing && !copy {
		return nil, errors.New("Missing source directory: only an explicit copy to an existing destination is allowed")
	}
	if !copy && inspection.Destination != m.Cwd {
		return nil, errors.New("Restoring at a different destination requires an explicit copy with a new session identity")
	}
	if inspection.Destination == "" {
		return nil, errors.New("Restoration requires an existing destination directory")
	}
	if opts.Confirmation != nil && !reflect.DeepEqual(opts.Confirmation, inspection.CopyConfirmation) {
		return nil, errors.New("Stale session copy confirmation: inspect the source revision and destination again")
	}
	return &PreparedRestoration{RestorationInspection: *inspection, Copy: copy, manager: m, options: opts}, nil
}

func (p *PreparedRestoration) AssertCurrent() error {
	current, err := InspectRestoration(p.manager, p.options.Destination)
	if err != nil {
		return err
	}
	if current.SourceRevision != p.SourceRevision {
		return &ConflictError{Expected: p.SourceRevision, Actual: current.SourceRevision}
	}
	if !reflect.DeepEqual(current, &p.RestorationInspection) {
		return errors.New("Session restoration source or destination changed after confirmation")
	}
	return nil
}

// RestoreCopy publishes a cross-project copy with a fresh identity, mirroring the
// reference export-tree → import flow. The source is preserved.
func RestoreCopy(p *PreparedRestoration) (*Manager, error) {
	if !p.Copy {
		return p.manager, nil
	}
	if err := p.AssertCurrent(); err != nil {
		return nil, err
	}
	portable, err := PrepareExport(p.manager.doc, ExportOptions{Scope: "tree", Format: "jsonl"}, transferContextFor(p.manager))
	if err != nil {
		return nil, err
	}
	imported, err := PrepareImport(portable)
	if err != nil {
		return nil, err
	}
	if err := publishDocument(p.Destination, imported); err != nil {
		return nil, err
	}
	canonical, err := utils.CanonicalPath(p.Destination, 0)
	if err != nil {
		return nil, err
	}
	return &Manager{Cwd: canonical, ID: imported.Header.SessionID, doc: imported}, nil
}

func PrepareInteractiveResume(cwd string, target ResumeTargetPayload) (*PreparedRestoration, bool, error) {
	source, err := Open(cmp.Or(target.Cwd, cwd), target.ID)
	if err != nil {
		return nil, false, err
	}
	opts := RestorationOptions{Copy: target.Copy, Destination: target.Destination}
	chooseDestination := false
	if opts.Destination == "" {
		missing, err := sourceDirectoryMissing(source.Cwd)
		if err != nil {
			return nil, false, err
		}
		if missing {
			chooseDestination = true
			opts.Copy, opts.Destination = true, cwd
		} else {
			opts.Destination = source.Cwd
		}
	}
	prepared, err := PrepareRestoration(source, cwd, opts)
	return prepared, chooseDestination, err
}

// PrepareHostResume keeps a running host in its trusted working directory.
// A session from another project must be copied after confirmation.
func PrepareHostResume(cwd string, target ResumeTargetPayload) (*PreparedRestoration, error) {
	wd, err := existingDirectory(cwd)
	if err != nil {
		return nil, err
	}
	if target.Destination != "" {
		dest, err := existingDirectory(target.Destination)
		if err != nil {
			return nil, err
		}
		if dest != wd {
			return nil, errors.New("Open the destination project to attach a session there")
		}
	}
	source, err := Open(cmp.Or(target.Cwd, wd), target.ID)
	if err != nil {
		return nil, err
	}
	opts := RestorationOptions{Destination: wd, Copy: target.Copy || source.Cwd != wd}
	return PrepareRestoration(source, wd, opts)
}

func (p *PreparedRestoration) CopyQuestion() string {
	return fmt.Sprintf("Copy session %s from %s into %s? The source session is preserved.", p.SourceSessionID, p.SourceCwd, p.Destination)
}
