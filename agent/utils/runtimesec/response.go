package runtimesec

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/sys/unix"
)

const maxQuarantineBytes = 512 << 20

var (
	ErrTargetChanged   = errors.New("the target has changed since it was reported")
	ErrTargetForbidden = errors.New("the target is not allowed for this action")
)

// Only locations the scanner reports as quarantinable are accepted. Shared
// system files are excluded because removing them can break the host.
var quarantineRoots = []string{"/tmp", "/var/tmp", "/dev/shm", "/home", "/etc/cron.d", "/etc/cron.hourly", "/etc/cron.daily"}

type QuarantineRecord struct {
	OriginalPath string `json:"originalPath"`
	StoredPath   string `json:"storedPath"`
	Mode         uint32 `json:"mode"`
	UID          int    `json:"uid"`
	GID          int    `json:"gid"`
	SHA256       string `json:"sha256"`
}

// KillProcess kills exactly the process instance that was reported. The pidfd
// is opened before the identity check, so a reused PID cannot be hit.
func KillProcess(pid int32, startTicks uint64) error {
	if pid <= 1 || startTicks == 0 || int(pid) == os.Getpid() {
		return ErrTargetForbidden
	}
	fd, err := unix.PidfdOpen(int(pid), 0)
	if errors.Is(err, unix.ESRCH) {
		return ErrTargetChanged
	}
	usePidfd := err == nil
	if err != nil && !errors.Is(err, unix.ENOSYS) {
		return fmt.Errorf("open process %d: %w", pid, err)
	}
	if usePidfd {
		defer unix.Close(fd)
	}
	current, err := ProcessStartTicks("/proc", pid)
	if err != nil || current != startTicks {
		return ErrTargetChanged
	}
	if usePidfd {
		return unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0)
	}
	return unix.Kill(int(pid), unix.SIGKILL)
}

// QuarantineFile stores a copy without permissions in dir and removes the
// original. No path component may be a symlink.
func QuarantineFile(path, dir string) (QuarantineRecord, error) {
	return quarantineFile("/", path, dir)
}

// RestoreFile puts a quarantined file back. It never overwrites a file.
func RestoreFile(record QuarantineRecord) error {
	return restoreFile("/", record)
}

func quarantineFile(root, path, dir string) (record QuarantineRecord, err error) {
	if !quarantineAllowed(path) {
		return record, ErrTargetForbidden
	}
	parent, err := openParent(root, path)
	if err != nil {
		return record, err
	}
	defer unix.Close(parent)
	name := filepath.Base(path)
	fd, err := unix.Openat(parent, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return record, fmt.Errorf("open %s: %w", path, err)
	}
	source := os.NewFile(uintptr(fd), path)
	defer source.Close()
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return record, err
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Size > maxQuarantineBytes {
		return record, ErrTargetForbidden
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return record, err
	}
	stored := filepath.Join(dir, uuid.NewString())
	target, err := os.OpenFile(stored, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o000)
	if err != nil {
		return record, err
	}
	defer func() {
		_ = target.Close()
		if err != nil {
			_ = os.Remove(stored)
		}
	}()
	digest := sha256.New()
	written, err := io.Copy(io.MultiWriter(target, digest), io.LimitReader(source, maxQuarantineBytes+1))
	if err != nil {
		return record, err
	}
	if written > maxQuarantineBytes {
		return record, ErrTargetForbidden
	}
	if err := target.Sync(); err != nil {
		return record, err
	}

	var current unix.Stat_t
	if err := unix.Fstatat(parent, name, &current, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return record, err
	}
	if current.Dev != stat.Dev || current.Ino != stat.Ino {
		return record, ErrTargetChanged
	}
	// Other hard links or open handles keep the inode alive, so drop the
	// dangerous bits before unlinking.
	if err := unix.Fchmod(fd, 0); err != nil {
		return record, err
	}
	if err := unix.Unlinkat(parent, name, 0); err != nil {
		_ = unix.Fchmod(fd, uint32(stat.Mode)&0o7777)
		return record, err
	}
	return QuarantineRecord{
		OriginalPath: path, StoredPath: stored, Mode: uint32(stat.Mode) & 0o7777,
		UID: int(stat.Uid), GID: int(stat.Gid), SHA256: hex.EncodeToString(digest.Sum(nil)),
	}, nil
}

func restoreFile(root string, record QuarantineRecord) (err error) {
	if !quarantineAllowed(record.OriginalPath) {
		return ErrTargetForbidden
	}
	source, err := os.OpenFile(record.StoredPath, os.O_RDONLY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer source.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, source); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != record.SHA256 {
		return ErrTargetChanged
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return err
	}

	parent, err := openParent(root, record.OriginalPath)
	if err != nil {
		return err
	}
	defer unix.Close(parent)
	name := filepath.Base(record.OriginalPath)
	fd, err := unix.Openat(parent, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return fmt.Errorf("restore %s: %w", record.OriginalPath, err)
	}
	target := os.NewFile(uintptr(fd), record.OriginalPath)
	defer func() {
		_ = target.Close()
		if err != nil {
			_ = unix.Unlinkat(parent, name, 0)
		}
	}()
	if _, err := io.Copy(target, source); err != nil {
		return err
	}
	if err := unix.Fchown(fd, record.UID, record.GID); err != nil {
		return err
	}
	// chown clears SUID and SGID, so the mode is restored last.
	if err := unix.Fchmod(fd, record.Mode); err != nil {
		return err
	}
	if err := target.Sync(); err != nil {
		return err
	}
	return os.Remove(record.StoredPath)
}

func quarantineAllowed(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	for _, root := range quarantineRoots {
		if strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}

func openParent(root, path string) (int, error) {
	const flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Open(root, flags, 0)
	if err != nil {
		return -1, err
	}
	for _, component := range strings.Split(strings.Trim(filepath.Dir(path), "/"), "/") {
		if component == "" {
			continue
		}
		next, err := unix.Openat(fd, component, flags, 0)
		_ = unix.Close(fd)
		if err != nil {
			return -1, fmt.Errorf("open parent of %s: %w", path, err)
		}
		fd = next
	}
	return fd, nil
}
