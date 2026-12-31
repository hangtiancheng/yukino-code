package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/process_info"
)

const (
	lockAcquireTimeout = 5 * time.Second
	lockStale          = 10 * time.Second
	lockMinBackoff     = 5 * time.Millisecond
	lockMaxBackoff     = 80 * time.Millisecond
)

type localLock struct {
	ch   chan struct{}
	refs int
}

var (
	locksMu sync.Mutex
	locks   = map[string]*localLock{}
)

func retainLock(dir string) (chan struct{}, func()) {
	locksMu.Lock()
	defer locksMu.Unlock()
	l := locks[dir]
	if l == nil {
		l = &localLock{ch: make(chan struct{}, 1)}
		locks[dir] = l
	}
	l.refs++
	return l.ch, func() {
		locksMu.Lock()
		defer locksMu.Unlock()
		l.refs--
		if l.refs == 0 {
			delete(locks, dir)
		}
	}
}

type lockContender struct {
	choosingPath string
	ticketPath   string
	ticketName   string
}

var (
	ticketNumberRe = regexp.MustCompile(`^ticket-(\d+)-`)
	lockOwnerPIDRe = regexp.MustCompile(`^(?:choosing-|ticket-\d+-)(\d+)-`)
)

func ticketNumber(entry string) int {
	match := ticketNumberRe.FindStringSubmatch(entry)
	if match == nil {
		return 0
	}
	n, _ := strconv.Atoi(match[1])
	return n
}

func lockOwnerPID(entry string) int {
	match := lockOwnerPIDRe.FindStringSubmatch(entry)
	if match == nil {
		return -1
	}
	pid, err := strconv.Atoi(match[1])
	if err != nil || pid <= 0 {
		return -1
	}
	return pid
}

// ownerIdentity is the best-effort process-instance identity recorded in a
// contender file: "<pid>" or "<pid>:<startTick>".
var ownerIdentity = sync.OnceValue(func() string {
	tick, _ := process_info.Probe(os.Getpid())
	if tick == "" {
		return strconv.Itoa(os.Getpid())
	}
	return strconv.Itoa(os.Getpid()) + ":" + tick
})

func recordedStartTick(entryPath string) string {
	content, err := os.ReadFile(entryPath)
	if err != nil {
		return ""
	}
	idx := strings.Index(string(content), ":")
	if idx < 0 {
		return ""
	}
	return string(content[idx+1:])
}

func createContender(lockDir string) (*lockContender, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("%d-%s", os.Getpid(), hex.EncodeToString(buf))
	choosingPath := filepath.Join(lockDir, "choosing-"+id)
	exclusive := os.O_WRONLY | os.O_CREATE | os.O_TRUNC | os.O_EXCL
	for {
		if err := MkdirPrivateSync(lockDir); err != nil {
			return nil, err
		}
		err := WritePrivateFileSync(choosingPath, []byte(ownerIdentity()), exclusive)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	entries, err := os.ReadDir(lockDir)
	if err != nil {
		os.Remove(choosingPath)
		return nil, err
	}
	maxNumber := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "ticket-") {
			if n := ticketNumber(entry.Name()); n > maxNumber {
				maxNumber = n
			}
		}
	}
	ticketName := fmt.Sprintf("ticket-%016d-%s", maxNumber+1, id)
	ticketPath := filepath.Join(lockDir, ticketName)
	if err := WritePrivateFileSync(ticketPath, []byte(ownerIdentity()), exclusive); err != nil {
		os.Remove(choosingPath)
		os.Remove(ticketPath)
		return nil, err
	}
	if err := os.Remove(choosingPath); err != nil {
		os.Remove(choosingPath)
		os.Remove(ticketPath)
		return nil, err
	}
	return &lockContender{choosingPath: choosingPath, ticketPath: ticketPath, ticketName: ticketName}, nil
}

func liveLockEntries(lockDir string, contender *lockContender, stale time.Duration) (choosing []string, tickets []string, resultErr error) {
	now := time.Now()
	entries, err := os.ReadDir(lockDir)
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range entries {
		entryPath := filepath.Join(lockDir, entry.Name())
		if entryPath == contender.choosingPath || entryPath == contender.ticketPath || !strings.HasPrefix(entry.Name(), "choosing-") && !strings.HasPrefix(entry.Name(), "ticket-") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) <= stale {
			continue
		}
		pid := lockOwnerPID(entry.Name())
		start, err := process_info.Probe(pid)
		dead := errors.Is(err, os.ErrProcessDone)
		if err == nil && start != "" {
			recorded := recordedStartTick(entryPath)
			dead = recorded != "" && recorded != start
		}
		if dead {
			os.Remove(entryPath)
		}
	}
	entries, err = os.ReadDir(lockDir)
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range entries {
		switch {
		case strings.HasPrefix(entry.Name(), "choosing-"):
			choosing = append(choosing, entry.Name())
		case strings.HasPrefix(entry.Name(), "ticket-"):
			tickets = append(tickets, entry.Name())
		}
	}
	sort.Strings(tickets)
	return choosing, tickets, nil
}

func releaseTicket(lockDir string, contender *lockContender) error {
	if err := os.Remove(contender.ticketPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	// Other contenders still holding tickets keep the directory alive.
	_ = os.Remove(lockDir)
	return nil
}

func acquireLock(filePath string, wait bool, stale time.Duration) (release func() error, err error) {
	lockDir, err := filepath.Abs(filePath + ".lock")
	if err != nil {
		return nil, err
	}
	ch, drop := retainLock(lockDir)
	defer func() {
		if release == nil {
			drop()
		}
	}()
	deadline := time.Now().Add(lockAcquireTimeout)
	if wait {
		timer := time.NewTimer(lockAcquireTimeout)
		defer timer.Stop()
		select {
		case ch <- struct{}{}:
		case <-timer.C:
			return nil, fmt.Errorf("file lock %s: timed out after %dms", lockDir, lockAcquireTimeout.Milliseconds())
		}
	} else {
		select {
		case ch <- struct{}{}:
		default:
			return nil, nil
		}
	}

	contender, err := createContender(lockDir)
	if err != nil {
		<-ch
		return nil, err
	}
	backoff := lockMinBackoff
	for {
		choosing, tickets, err := liveLockEntries(lockDir, contender, stale)
		if err != nil {
			_ = releaseTicket(lockDir, contender)
			<-ch
			return nil, err
		}
		if len(choosing) == 0 && len(tickets) > 0 && tickets[0] == contender.ticketName {
			var releaseMu sync.Mutex
			released := false
			return func() error {
				releaseMu.Lock()
				defer releaseMu.Unlock()
				if released {
					return nil
				}
				if err := releaseTicket(lockDir, contender); err != nil {
					return err
				}
				released = true
				<-ch
				drop()
				return nil
			}, nil
		}

		if !wait || !time.Now().Before(deadline) {
			releaseErr := releaseTicket(lockDir, contender)
			<-ch
			if releaseErr != nil {
				return nil, releaseErr
			}
			if !wait {
				return nil, nil
			}
			return nil, fmt.Errorf("file lock %s: timed out after %dms", lockDir, lockAcquireTimeout.Milliseconds())
		}
		jitter, _ := rand.Int(rand.Reader, big.NewInt(int64(backoff)))
		time.Sleep(backoff + time.Duration(jitter.Int64()))
		backoff *= 2
		if backoff > lockMaxBackoff {
			backoff = lockMaxBackoff
		}
	}
}

// TryAcquireFileSyncLock returns a release function, or nil when the lock is
// held elsewhere.
func TryAcquireFileSyncLock(filePath string) (func() error, error) {
	return acquireLock(filePath, false, lockStale)
}

func WithFileSyncLock(filePath string, fn func() error) (resultErr error) {
	release, err := acquireLock(filePath, true, lockStale)
	if err != nil {
		return err
	}
	if release == nil {
		return fmt.Errorf("file lock %s: acquisition failed", filePath)
	}
	defer func() {
		if err := release(); err != nil {
			resultErr = err
		}
	}()
	return fn()
}

func TryAcquireRunLock(path string) (func() error, error) {
	return acquireLock(path, false, 0)
}
