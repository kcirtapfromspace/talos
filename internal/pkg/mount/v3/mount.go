// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package mount handles filesystem mount operations.
package mount

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// BindReadonly creates a common way to create a readonly bind mounted destination.
func BindReadonly(src, dst string) error {
	sourceFD, err := unix.OpenTree(unix.AT_FDCWD, src, unix.OPEN_TREE_CLONE|unix.OPEN_TREE_CLOEXEC)
	if err != nil {
		if errors.Is(err, unix.EINVAL) {
			return bindReadonlyFallback(src, dst)
		}

		return fmt.Errorf("failed to opentree source %s: %w", src, err)
	}

	defer unix.Close(sourceFD) //nolint:errcheck

	if err := unix.MountSetattr(sourceFD, "", unix.AT_EMPTY_PATH, &unix.MountAttr{
		Attr_set: unix.MOUNT_ATTR_RDONLY,
	}); err != nil {
		if errors.Is(err, unix.EINVAL) {
			return bindReadonlyFallback(src, dst)
		}

		return fmt.Errorf("failed to set mount attribute: %w", err)
	}

	if err := unix.MoveMount(sourceFD, "", unix.AT_FDCWD, dst, unix.MOVE_MOUNT_F_EMPTY_PATH); err != nil {
		if errors.Is(err, unix.EINVAL) {
			return bindReadonlyFallback(src, dst)
		}

		return fmt.Errorf("failed to move mount from %s to %s: %w", src, dst, err)
	}

	return nil
}

// BindReadonlyFd creates a common way to create a readonly bind mounted destination.
func BindReadonlyFd(dfd int, dst string) error {
	sourceFD, err := unix.OpenTree(dfd, "", unix.OPEN_TREE_CLONE|unix.OPEN_TREE_CLOEXEC|unix.AT_EMPTY_PATH)
	if err != nil {
		if errors.Is(err, unix.EINVAL) {
			return bindReadonlyFdFallback(dfd, dst)
		}

		return fmt.Errorf("failed to opentree: %w", err)
	}

	defer unix.Close(sourceFD) //nolint:errcheck

	if err := unix.MountSetattr(sourceFD, "", unix.AT_EMPTY_PATH, &unix.MountAttr{
		Attr_set: unix.MOUNT_ATTR_RDONLY,
	}); err != nil {
		if errors.Is(err, unix.EINVAL) {
			return bindReadonlyFdFallback(dfd, dst)
		}

		return fmt.Errorf("failed to set mount attribute: %w", err)
	}

	if err := unix.MoveMount(sourceFD, "", unix.AT_FDCWD, dst, unix.MOVE_MOUNT_F_EMPTY_PATH); err != nil {
		if errors.Is(err, unix.EINVAL) {
			return bindReadonlyFdFallback(dfd, dst)
		}

		return fmt.Errorf("failed to move mount to %s: %w", dst, err)
	}

	return nil
}

func bindReadonlyFallback(src, dst string) error {
	if err := ensureBindTargetFromPath(src, dst); err != nil {
		return err
	}

	if err := unix.Mount(src, dst, "", unix.MS_BIND, ""); err != nil {
		return fmt.Errorf("failed to bind mount %s to %s: %w", src, dst, err)
	}

	if err := unix.Mount("", dst, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY, ""); err != nil {
		return fmt.Errorf("failed to remount %s readonly: %w", dst, err)
	}

	return nil
}

func bindReadonlyFdFallback(dfd int, dst string) error {
	if err := ensureBindTargetFromFD(dfd, dst); err != nil {
		return err
	}

	src := fmt.Sprintf("/proc/self/fd/%d", dfd)
	return bindReadonlyFallback(src, dst)
}

func ensureBindTargetFromPath(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("failed to stat bind source %s: %w", src, err)
	}

	if info.IsDir() {
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return fmt.Errorf("failed to mkdir bind target %s: %w", dst, err)
		}

		return nil
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("failed to mkdir bind target parent %s: %w", filepath.Dir(dst), err)
	}

	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("failed to create bind target file %s: %w", dst, err)
	}

	return f.Close()
}

func ensureBindTargetFromFD(fd int, dst string) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return fmt.Errorf("failed to fstat bind source fd=%d: %w", fd, err)
	}

	if st.Mode&unix.S_IFMT == unix.S_IFDIR {
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return fmt.Errorf("failed to mkdir bind target %s: %w", dst, err)
		}

		return nil
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("failed to mkdir bind target parent %s: %w", filepath.Dir(dst), err)
	}

	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("failed to create bind target file %s: %w", dst, err)
	}

	return f.Close()
}
