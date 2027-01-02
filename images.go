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
	"github.com/gen2brain/heic"
)

var extensions = []string{".jpg", ".jpeg", ".png", ".heic", ".heif"}

// The HEIC decoder registers only the HEVC brands. A HEIF file may declare the
// generic brand "mif1" instead.
func init() {
	image.RegisterFormat("heic", "????ftypmif1", heic.Decode, heic.DecodeConfig)
}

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

// newFingerprinter returns the Hasher that reads real photos. A HEIC too big to
// decode within memoryCap bytes fails with ErrTooLarge. Zero means no cap.
func newFingerprinter(memoryCap int64) Hasher {
	return func(filePath string) (Fingerprint, error) {
		return readFingerprint(filePath, memoryCap)
	}
}

// readFingerprint reads the perceptual hash and dimensions of an image file
func readFingerprint(filePath string, memoryCap int64) (Fingerprint, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return Fingerprint{}, fmt.Errorf("fail to open file %s: %v", filePath, err)
	}
	defer file.Close()

	if memoryCap > 0 {
		if err := checkSize(file, memoryCap); err != nil {
			return Fingerprint{}, fmt.Errorf("fail to check the size of %s: %w", filePath, err)
		}
	}
	img, _, err := image.Decode(file)
	if err != nil {
		return Fingerprint{}, fmt.Errorf("fail to decode image %s: %v", filePath, err)
	}
	hash, err := goimagehash.PerceptionHash(img)
	if err != nil {
		return Fingerprint{}, err
	}
	size := img.Bounds().Size()
	return Fingerprint{Hash: hash.GetHash(), Details: Details{Width: size.X, Height: size.Y}}, nil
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

	p := &pendingPhotos{lib: lib, quiet: quiet, timers: map[string]*time.Timer{}}
	defer p.stopAll()

	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-watcher.Events:
			if !ok {
				return fmt.Errorf("folder watcher closed unexpectedly")
			}
			p.handle(event)
		case err, ok := <-watcher.Errors:
			if !ok {
				return fmt.Errorf("folder watcher closed unexpectedly")
			}
			log.Printf("folder watcher error: %v", err)
		}
	}
}

// pendingPhotos holds photos that are still being written, each with a timer
// that fires once the photo has had no writes for the quiet period.
type pendingPhotos struct {
	lib    *Library
	quiet  time.Duration
	mu     sync.Mutex
	timers map[string]*time.Timer
}

func (p *pendingPhotos) handle(event fsnotify.Event) {
	path := filepath.Clean(event.Name)
	if !p.lib.watchable(path) {
		return
	}
	switch {
	case event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename):
		p.cancel(path)
		p.lib.Forget(path)
	case event.Has(fsnotify.Create) || event.Has(fsnotify.Write):
		p.wait(path)
	}
}

// wait (re)starts the quiet period of a photo.
func (p *pendingPhotos) wait(path string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t, ok := p.timers[path]; ok {
		t.Reset(p.quiet)
		return
	}
	p.timers[path] = time.AfterFunc(p.quiet, func() { p.settle(path) })
}

func (p *pendingPhotos) cancel(path string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t, ok := p.timers[path]; ok {
		t.Stop()
		delete(p.timers, path)
	}
}

// settle fingerprints a photo that has stopped changing. A file that can't be
// read is logged and skipped; the watcher keeps going.
func (p *pendingPhotos) settle(path string) {
	p.mu.Lock()
	delete(p.timers, path)
	p.mu.Unlock()
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	if err := p.lib.AddFile(path); err != nil {
		log.Printf("skip image %s: %v", path, err)
		return
	}
	log.Printf("new or changed photo: %s", path)
}

func (p *pendingPhotos) stopAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, t := range p.timers {
		t.Stop()
	}
}
