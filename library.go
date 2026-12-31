package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Config holds configuration options for the program
type Config struct {
	Folder      string
	TrashBin    string
	IsRecursive bool
	DryRun      bool
}

// Hasher computes the fingerprint of a photo; equal fingerprints mean Duplicates.
type Hasher func(path string) (uint64, error)

var (
	ErrScanInProgress = errors.New("a scan is already running")
	ErrNotInLibrary   = errors.New("photo is not in the library")
)

// Group is a Duplicate Group as shown in the web page.
type Group struct {
	Hash  string   `json:"hash"`
	Files []string `json:"files"`
}

// ScanStatus reports scan progress to the web page.
type ScanStatus struct {
	Scanning   bool `json:"scanning"`
	Done       int  `json:"done"`
	Total      int  `json:"total"`
	Skipped    int  `json:"skipped"`
	Generation int  `json:"generation"` // increments each time a scan's results go live
}

// index maps fingerprints to photos, and photos back to their fingerprint.
type index struct {
	byHash map[uint64][]string
	byPath map[string]uint64
}

func newIndex() *index {
	return &index{byHash: map[uint64][]string{}, byPath: map[string]uint64{}}
}

func (ix *index) add(path string, hash uint64) {
	ix.remove(path)
	ix.byPath[path] = hash
	ix.byHash[hash] = append(ix.byHash[hash], path)
}

func (ix *index) remove(path string) {
	hash, ok := ix.byPath[path]
	if !ok {
		return
	}
	delete(ix.byPath, path)
	files := ix.byHash[hash]
	for i, f := range files {
		if f == path {
			files = append(files[:i], files[i+1:]...)
			break
		}
	}
	if len(files) == 0 {
		delete(ix.byHash, hash)
	} else {
		ix.byHash[hash] = files
	}
}

// change is an update made while a scan runs, replayed onto the scan's results.
type change struct {
	path   string
	hash   uint64
	remove bool
}

// Library is the photo folder being deduplicated, with its current results.
type Library struct {
	root      string
	trash     string
	recursive bool
	hash      Hasher

	hashMu sync.Mutex // fingerprint one photo at a time, to keep memory low

	mu       sync.Mutex
	idx      *index
	status   ScanStatus
	journal  []change // changes made during the running scan
	scanDone chan struct{}
}

func NewLibrary(cfg Config, hasher Hasher) (*Library, error) {
	root, err := filepath.Abs(cfg.Folder)
	if err != nil {
		return nil, err
	}
	lib := &Library{root: root, recursive: cfg.IsRecursive, hash: hasher, idx: newIndex()}
	if cfg.TrashBin != "" {
		trash, err := filepath.Abs(cfg.TrashBin)
		if err != nil {
			return nil, err
		}
		if trash == root {
			return nil, fmt.Errorf("the trash bin cannot be the library folder itself: %s", root)
		}
		lib.trash = trash
	}
	return lib, nil
}

// skipDir reports whether a folder must not be scanned.
func (l *Library) skipDir(path string) bool {
	if path == l.root {
		return false
	}
	name := filepath.Base(path)
	return !l.recursive || name == "@eaDir" || strings.HasPrefix(name, ".") || path == l.trash
}

// watchable reports whether a file event in the watched folder concerns a photo.
func (l *Library) watchable(path string) bool {
	return isImageFile(path) && filepath.Dir(path) == l.root
}

func (l *Library) fingerprint(path string) (uint64, error) {
	l.hashMu.Lock()
	defer l.hashMu.Unlock()
	return l.hash(path)
}

// StartRescan scans the whole library in the background. The previous results
// stay usable until the new ones are complete.
func (l *Library) StartRescan() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.status.Scanning {
		return ErrScanInProgress
	}
	l.status = ScanStatus{Scanning: true, Generation: l.status.Generation}
	l.journal = nil
	l.scanDone = make(chan struct{})
	go l.scan(l.scanDone)
	return nil
}

// Rescan scans the whole library and waits for it to finish.
func (l *Library) Rescan() error {
	if err := l.StartRescan(); err != nil {
		return err
	}
	l.WaitScan()
	return nil
}

// WaitScan waits for the running scan, if any.
func (l *Library) WaitScan() {
	l.mu.Lock()
	done := l.scanDone
	l.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (l *Library) scan(done chan struct{}) {
	defer close(done)
	log.Printf("scanning %s", l.root)

	var photos []string
	err := filepath.WalkDir(l.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			log.Printf("skip %s: %v", path, err)
			if d != nil && d.IsDir() && path != l.root {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if l.skipDir(path) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && isImageFile(path) {
			photos = append(photos, path)
		}
		return nil
	})
	if err != nil {
		log.Printf("scan of %s failed: %v", l.root, err)
	}

	l.mu.Lock()
	l.status.Total = len(photos)
	l.mu.Unlock()

	fresh := newIndex()
	skipped := 0
	for i, path := range photos {
		hash, err := l.fingerprint(path)
		if err != nil {
			skipped++
			log.Printf("skip image %s: %v", path, err)
		} else {
			fresh.add(path, hash)
		}
		l.mu.Lock()
		l.status.Done, l.status.Skipped = i+1, skipped
		l.mu.Unlock()
	}

	l.mu.Lock()
	for _, c := range l.journal {
		if c.remove {
			fresh.remove(c.path)
		} else {
			fresh.add(c.path, c.hash)
		}
	}
	l.journal = nil
	l.idx = fresh
	l.status.Scanning = false
	l.status.Generation++
	l.mu.Unlock()
	log.Printf("scan done: %d images, %d skipped", len(photos), skipped)
}

// record applies a change to the live results, and to the running scan's results.
func (l *Library) record(c change) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c.remove {
		l.idx.remove(c.path)
	} else {
		l.idx.add(c.path, c.hash)
	}
	if l.status.Scanning {
		l.journal = append(l.journal, c)
	}
}

// AddFile fingerprints a new or changed photo.
func (l *Library) AddFile(path string) error {
	hash, err := l.fingerprint(path)
	if err != nil {
		l.Forget(path)
		return err
	}
	l.record(change{path: path, hash: hash})
	return nil
}

// Forget drops a photo that is no longer in the library.
func (l *Library) Forget(path string) {
	l.record(change{path: path, remove: true})
}

func (l *Library) indexed(path string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok := l.idx.byPath[path]
	return ok
}

// Delete moves a photo to the trash bin, or removes it when there is none.
func (l *Library) Delete(path string) error {
	if !l.indexed(path) {
		return ErrNotInLibrary
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		l.Forget(path)
		return fmt.Errorf("photo no longer exists: %s", path)
	}
	if l.trash == "" {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("failed to delete %s: %w", path, err)
		}
	} else if err := moveToTrash(l.root, l.trash, path); err != nil {
		return err
	}
	l.Forget(path)
	log.Printf("removed %s", path)
	return nil
}

// DeleteAllDuplicates keeps the largest existing photo of every Duplicate Group
// (the Keeper) and removes the others. It keeps going after a failure.
func (l *Library) DeleteAllDuplicates() error {
	var errs []error
	for _, g := range l.Groups() {
		var keeper string
		var keeperSize int64 = -1
		var present []string
		for _, f := range g.Files {
			info, err := os.Stat(f)
			if err != nil {
				l.Forget(f)
				continue
			}
			present = append(present, f)
			if info.Size() > keeperSize {
				keeper, keeperSize = f, info.Size()
			}
		}
		if len(present) < 2 {
			continue
		}
		for _, f := range present {
			if f == keeper {
				continue
			}
			if _, err := os.Stat(keeper); err != nil {
				errs = append(errs, fmt.Errorf("keeper %s disappeared, group left as is", keeper))
				break
			}
			if err := l.Delete(f); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// Groups returns every Duplicate Group, in a stable order.
func (l *Library) Groups() []Group {
	l.mu.Lock()
	defer l.mu.Unlock()
	var groups []Group
	for hash, files := range l.idx.byHash {
		if len(files) < 2 {
			continue
		}
		sorted := append([]string(nil), files...)
		sort.Strings(sorted)
		groups = append(groups, Group{Hash: fmt.Sprint(hash), Files: sorted})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Files[0] < groups[j].Files[0] })
	return groups
}

func (l *Library) Status() ScanStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}
