package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var ErrTrashOccupied = errors.New("a file with the same path is already in the trash bin")

// rename is replaceable in tests to simulate a move across devices.
var rename = os.Rename

// moveToTrash moves a photo into the trash bin at the same relative path it had
// in the library. It never overwrites a file already in the trash bin.
func moveToTrash(root, trash, path string) error {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%s is not inside the library %s", path, root)
	}
	dest := filepath.Join(trash, rel)
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("%w: %s", ErrTrashOccupied, dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("failed to create folder in the trash bin: %w", err)
	}
	err = rename(path, dest)
	if errors.Is(err, syscall.EXDEV) {
		return copyThenRemove(path, dest)
	}
	if err != nil {
		return fmt.Errorf("failed to move %s to the trash bin: %w", path, err)
	}
	return nil
}

// copyThenRemove moves a file between devices, keeping its modification time.
func copyThenRemove(src, dest string) (err error) {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%w: %s", ErrTrashOccupied, dest)
	}
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", dest, err)
	}
	defer func() {
		if err != nil {
			os.Remove(dest)
		}
	}()
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("failed to copy %s: %w", src, err)
	}
	if err = out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	if err = os.Chtimes(dest, info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	if err = os.Remove(src); err != nil {
		return fmt.Errorf("copied to the trash bin but failed to remove %s: %w", src, err)
	}
	return nil
}
