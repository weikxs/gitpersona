package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const uiLockName = "ui.lock"

// lockUI makes sure only one configuration page runs, so two pages never edit
// the configuration at the same time. It holds an advisory lock on the lock
// file, which the system drops when the process ends, so a page that did not
// stop cleanly never leaves a lock behind. The returned function releases it.
func lockUI(configDir string) (func(), error) {
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(configDir, uiLockName)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		if pid := lockOwner(path); pid > 0 {
			return nil, fmt.Errorf("the configuration page is already open (process %d); use that page, "+
				"or close it with Close page or Ctrl-C first. If that tab or terminal is gone, stop it with `kill %d`", pid, pid)
		}
		return nil, errors.New("the configuration page is already open; use that page, " +
			"or close it with Close page or Ctrl-C first")
	}
	// The process id only helps the user find the page that holds the lock.
	if err := f.Truncate(0); err == nil {
		_, _ = f.Seek(0, io.SeekStart)
		_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
	}
	// The file stays: removing it while another process has it open would
	// let that process and a third one each lock a different file.
	return func() {
		_ = f.Truncate(0)
		_ = f.Close()
	}, nil
}

func lockOwner(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return pid
}
