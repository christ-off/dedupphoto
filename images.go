package main

import (
	"context"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/corona10/goimagehash"
	"github.com/fsnotify/fsnotify"
)

var extensions = []string{".jpg", ".jpeg", ".png", ".gif", ".bmp"}

// isImageFile returns true if the given file has a valid image extension
func isImageFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range extensions {
		if e == ext {
			return true
		}
	}
	return false
}

// calculateHash calculates the perceptual hash of an image file
func calculateHash(filePath string) (uint64, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return 0, fmt.Errorf("fail to open file %s: %v", filePath, err)
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return 0, fmt.Errorf("fail to decode image %s: %v", filePath, err)
	}
	hash, err := goimagehash.PerceptionHash(img)
	if err != nil {
		return 0, err
	}
	return hash.GetHash(), nil
}

// watchFolder follows photos added, changed, removed or renamed in the top
// library folder (subfolders are covered by scans, see docs/adr/0001). A photo
// is read once it has had no writes for the quiet period. ready, if not nil, is
// closed once the watch is active.
func watchFolder(ctx context.Context, lib *Library, quiet time.Duration, ready chan<- struct{}) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer watcher.Close()
	if err := watcher.Add(lib.root); err != nil {
		return err
	}
	if ready != nil {
		close(ready)
	}

	var mu sync.Mutex
	pending := map[string]*time.Timer{}
	defer func() {
		mu.Lock()
		for _, t := range pending {
			t.Stop()
		}
		mu.Unlock()
	}()

	settle := func(path string) {
		mu.Lock()
		delete(pending, path)
		mu.Unlock()
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return
		}
		if err := lib.AddFile(path); err != nil {
			log.Printf("skip image %s: %v", path, err)
			return
		}
		log.Printf("new or changed photo: %s", path)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-watcher.Events:
			if !ok {
				return fmt.Errorf("folder watcher closed unexpectedly")
			}
			path := filepath.Clean(event.Name)
			if !lib.watchable(path) {
				continue
			}
			mu.Lock()
			if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
				if t, ok := pending[path]; ok {
					t.Stop()
					delete(pending, path)
				}
				mu.Unlock()
				lib.Forget(path)
				continue
			}
			if event.Has(fsnotify.Create) || event.Has(fsnotify.Write) {
				if t, ok := pending[path]; ok {
					t.Reset(quiet)
				} else {
					pending[path] = time.AfterFunc(quiet, func() { settle(path) })
				}
			}
			mu.Unlock()
		case err, ok := <-watcher.Errors:
			if !ok {
				return fmt.Errorf("folder watcher closed unexpectedly")
			}
			log.Printf("folder watcher error: %v", err)
		}
	}
}
