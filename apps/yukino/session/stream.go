package session

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/google/uuid"
)

func ParseJSONL(data []byte, completeTools bool) (*Document, error) {
	if len(data) > maxStreamBytes {
		return nil, fmt.Errorf("%w: byte limit exceeded", invalidRecord)
	}
	if !utf8.Valid(data) {
		return nil, invalidRecord
	}
	lines := bytes.Split(data, []byte("\n"))
	if len(lines[len(lines)-1]) != 0 {
		return nil, fmt.Errorf("%w: incomplete JSONL record", invalidRecord)
	}
	lines = lines[:len(lines)-1]
	if len(lines) == 0 {
		return nil, fmt.Errorf("%w: incomplete JSONL record", invalidRecord)
	}
	if len(lines) > maxRecords {
		return nil, fmt.Errorf("%w: record limit exceeded", invalidRecord)
	}
	var header Header
	var records []map[string]any
	for i, line := range lines {
		if len(line) >= maxRecordBytes {
			return nil, fmt.Errorf("%w: record byte limit exceeded", invalidRecord)
		}
		if len(line) == 0 {
			return nil, fmt.Errorf("%w at line %d: invalid JSON", invalidRecord, i+1)
		}
		var raw map[string]any
		if err := json.Unmarshal(line, &raw); err != nil {
			return nil, fmt.Errorf("%w at line %d: %v", invalidRecord, i+1, err)
		}
		if err := boundedJSON(raw); err != nil {
			return nil, err
		}
		if i == 0 {
			h, err := headerFromRaw(raw)
			if err != nil {
				return nil, err
			}
			header = h
		} else {
			records = append(records, raw)
		}
	}
	return validateRecords(header, records, completeTools)
}

func SerializeJSONL(doc *Document) ([]byte, error) {
	if len(doc.Records)+1 > maxRecords {
		return nil, fmt.Errorf("%w: record limit exceeded", invalidRecord)
	}
	var buf bytes.Buffer
	total := 0
	appendLine := func(v any) error {
		blob, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if len(blob)+1 > maxRecordBytes {
			return fmt.Errorf("%w: record byte limit exceeded", invalidRecord)
		}
		total += len(blob) + 1
		if total > maxStreamBytes {
			return fmt.Errorf("%w: byte limit exceeded", invalidRecord)
		}
		buf.Write(blob)
		buf.WriteByte('\n')
		return nil
	}
	if err := appendLine(doc.Header); err != nil {
		return nil, err
	}
	for _, raw := range doc.Records {
		if err := appendLine(raw); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func checkedTransferParent(path string) (os.FileInfo, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errUnsafeTransferFile
	}
	parent := filepath.Dir(path)
	realParent, err := filepath.EvalSymlinks(parent)
	if err != nil || realParent != parent {
		return nil, errUnsafeTransferFile
	}
	info, err := os.Lstat(parent)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errUnsafeTransferFile
	}
	return info, nil
}

func sameInode(a, b os.FileInfo) bool {
	ad, bd := detailsOf(a), detailsOf(b)
	return ad.dev == bd.dev && ad.ino == bd.ino
}

func ReadTransferFile(path string) ([]byte, error) {
	parent, err := checkedTransferParent(path)
	if err != nil {
		return nil, err
	}
	named, err := os.Lstat(path)
	if err != nil || !named.Mode().IsRegular() || named.Mode()&os.ModeSymlink != 0 || detailsOf(named).nlink != 1 {
		return nil, errUnsafeTransferFile
	}
	f, err := openNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	beforeInfo, err := f.Stat()
	if err != nil {
		return nil, err
	}
	before := detailsOf(beforeInfo)
	if !beforeInfo.Mode().IsRegular() || before.nlink != 1 || !sameInode(beforeInfo, named) {
		return nil, errUnsafeTransferFile
	}
	if beforeInfo.Size() > maxStreamBytes {
		return nil, fmt.Errorf("%w: byte limit exceeded", invalidRecord)
	}
	data := make([]byte, beforeInfo.Size())
	if _, err := readFull(f, data); err != nil {
		return nil, fmt.Errorf("%w: byte limit exceeded", invalidRecord)
	}
	afterInfo, err := f.Stat()
	if err != nil {
		return nil, err
	}
	after := detailsOf(afterInfo)
	currentParent, err := checkedTransferParent(path)
	if err != nil || !sameInode(currentParent, parent) {
		return nil, errUnsafeTransferFile
	}
	current, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != beforeInfo.Size() || afterInfo.Size() != beforeInfo.Size() ||
		after.mtimeNs != before.mtimeNs || after.ctimeNs != before.ctimeNs || after.nlink != 1 || !sameInode(current, beforeInfo) {
		return nil, errUnsafeTransferFile
	}
	return data, nil
}

func readFull(f *os.File, data []byte) (int, error) {
	total := 0
	for total < len(data) {
		n, err := f.Read(data[total:])
		total += n
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, fmt.Errorf("short read")
		}
	}
	return total, nil
}

func WriteTransferFile(path string, data []byte) error {
	parent, err := checkedTransferParent(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("Session export destination already exists: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	if len(data) > maxStreamBytes {
		return fmt.Errorf("%w: byte limit exceeded", invalidRecord)
	}
	tempDir, err := os.MkdirTemp(filepath.Dir(path), ".yukino-transfer-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)
	temporary := filepath.Join(tempDir, uuid.NewString())
	f, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL|noFollowFlag, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	syncErr := f.Sync()
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if syncErr != nil {
		return syncErr
	}
	if closeErr != nil {
		return closeErr
	}
	currentParent, err := checkedTransferParent(path)
	if err != nil || !sameInode(currentParent, parent) {
		return errUnsafeTransferFile
	}
	named, err := os.Lstat(temporary)
	if err != nil {
		return err
	}
	opened, err := openNoFollow(temporary)
	if err != nil {
		return err
	}
	info, statErr := opened.Stat()
	opened.Close()
	if statErr != nil || !sameInode(named, info) || detailsOf(info).nlink != 1 {
		return errUnsafeTransferFile
	}
	return os.Link(temporary, path)
}
