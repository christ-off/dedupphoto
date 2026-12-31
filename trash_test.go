package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestMoveToTrashKeepsFolderLayout(t *testing.T) {
	base := t.TempDir()
	root, trash := filepath.Join(base, "photos"), filepath.Join(base, "trash")
	src := writeFile(t, filepath.Join(root, "2023", "Holiday", "IMG_0001.jpg"), "x")
	os.MkdirAll(trash, 0o755)

	if err := moveToTrash(root, trash, src); err != nil {
		t.Fatal(err)
	}
	if exists(src) || !exists(filepath.Join(trash, "2023", "Holiday", "IMG_0001.jpg")) {
		t.Fatal("photo not moved to the same place in the trash bin")
	}
}

func TestMoveToTrashRefusesWhenPathTaken(t *testing.T) {
	base := t.TempDir()
	root, trash := filepath.Join(base, "photos"), filepath.Join(base, "trash")
	src := writeFile(t, filepath.Join(root, "2023", "IMG_0001.jpg"), "new")
	old := writeFile(t, filepath.Join(trash, "2023", "IMG_0001.jpg"), "old")

	err := moveToTrash(root, trash, src)
	if !errors.Is(err, ErrTrashOccupied) {
		t.Fatalf("err = %v, want ErrTrashOccupied", err)
	}
	if !exists(src) {
		t.Fatal("photo removed although the trash path was taken")
	}
	if data, _ := os.ReadFile(old); string(data) != "old" {
		t.Fatal("photo already in the trash bin was overwritten")
	}
}

func TestMoveToTrashAcrossDevicesCopies(t *testing.T) {
	base := t.TempDir()
	root, trash := filepath.Join(base, "photos"), filepath.Join(base, "trash")
	src := writeFile(t, filepath.Join(root, "a", "IMG.jpg"), "content")
	mtime := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(src, mtime, mtime)
	os.MkdirAll(trash, 0o755)

	orig := rename
	rename = func(string, string) error { return &os.LinkError{Op: "rename", Err: syscall.EXDEV} }
	defer func() { rename = orig }()

	if err := moveToTrash(root, trash, src); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(trash, "a", "IMG.jpg")
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != "content" {
		t.Fatalf("copy failed: %v %q", err, data)
	}
	if exists(src) {
		t.Fatal("source still exists after cross-device move")
	}
	if info, _ := os.Stat(dest); !info.ModTime().Equal(mtime) {
		t.Fatalf("modification time not kept: %v", info.ModTime())
	}
}

func TestMoveToTrashRejectsPathOutsideLibrary(t *testing.T) {
	base := t.TempDir()
	src := writeFile(t, filepath.Join(base, "elsewhere.jpg"), "x")
	if err := moveToTrash(filepath.Join(base, "photos"), filepath.Join(base, "trash"), src); err == nil {
		t.Fatal("expected an error")
	}
	if !exists(src) {
		t.Fatal("file outside the library was moved")
	}
}
