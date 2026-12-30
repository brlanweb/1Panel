package runtimesec

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestKillProcessRequiresSameInstance(t *testing.T) {
	command := exec.Command("sleep", "60")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	t.Cleanup(func() { _ = command.Process.Kill() })

	pid := int32(command.Process.Pid)
	ticks, err := ProcessStartTicks("/proc", pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := KillProcess(pid, ticks+1); !errors.Is(err, ErrTargetChanged) {
		t.Fatalf("a different process instance must be refused, got %v", err)
	}
	for _, protected := range []int32{0, 1, int32(os.Getpid())} {
		if err := KillProcess(protected, 1); !errors.Is(err, ErrTargetForbidden) {
			t.Fatalf("pid %d must be protected, got %v", protected, err)
		}
	}
	if err := KillProcess(pid, ticks); err != nil {
		t.Fatal(err)
	}
	if err := <-exited; err == nil {
		t.Fatal("process was not killed")
	}
}

func TestQuarantineAndRestore(t *testing.T) {
	root, store := t.TempDir(), filepath.Join(t.TempDir(), "quarantine")
	mode := os.FileMode(0o755) | os.ModeSetuid
	writeHostFile(t, root, "/tmp/rootshell", "payload", mode)

	record, err := quarantineFile(root, "/tmp/rootshell", store)
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(root, "tmp/rootshell")
	if _, err := os.Lstat(original); !os.IsNotExist(err) {
		t.Fatal("original file still exists")
	}
	info, err := os.Stat(record.StoredPath)
	if err != nil || info.Mode().Perm() != 0 {
		t.Fatalf("stored file must have no permissions: %v %v", info, err)
	}

	writeHostFile(t, root, "/tmp/rootshell", "new", 0o644)
	if err := restoreFile(root, record); err == nil {
		t.Fatal("restore must not overwrite an existing file")
	}
	if content, _ := os.ReadFile(original); string(content) != "new" {
		t.Fatal("existing file was modified")
	}
	if err := os.Remove(original); err != nil {
		t.Fatal(err)
	}
	if err := restoreFile(root, record); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(original)
	if err != nil || info.Mode() != mode {
		t.Fatalf("mode not restored: %v %v", info, err)
	}
}

func TestQuarantineRefusesUnsafePaths(t *testing.T) {
	root, store := t.TempDir(), t.TempDir()
	writeHostFile(t, root, "/etc/passwd", "keep", 0o644)
	writeHostFile(t, root, "/tmp/real/file", "keep", 0o644)
	for link, target := range map[string]string{"tmp/link": "etc/passwd", "tmp/dir": "etc"} {
		if err := os.Symlink(filepath.Join(root, target), filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"/etc/passwd", "/tmp/../etc/passwd", "tmp/real/file", "/tmp/link", "/tmp/dir/passwd", "/tmp/real"} {
		if _, err := quarantineFile(root, path, store); err == nil {
			t.Errorf("quarantine of %q must be refused", path)
		}
	}
	if content, err := os.ReadFile(filepath.Join(root, "etc/passwd")); err != nil || string(content) != "keep" {
		t.Fatal("protected file was changed")
	}
}
