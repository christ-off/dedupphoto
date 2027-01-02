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
	"time"
)

// Config holds configuration options for the program
type Config struct {
	Folder      string
	TrashBin    string
	IsRecursive bool
	DryRun      bool
}

// Details is what a Hasher reads from a photo besides its hash.
type Details struct {
	Width, Height int       // zero when unknown
	CaptureDate   time.Time // zero when not read
}

// Fingerprint is what a Hasher reads from one opening of a photo.
type Fingerprint struct {
	Hash uint64 // equal hashes mean Duplicates
	Details
}

// Hasher computes the fingerprint of a photo.
type Hasher func(path string) (Fingerprint, error)

// Facts is what the index knows about a photo to compare it with others.
type Facts struct {
	Size    int64
	ModTime time.Time
	Details
}

var (
	ErrScanInProgress = errors.New("a scan is already running")
	ErrNotInLibrary   = errors.New("photo is not in the library")
	ErrLastPhoto      = errors.New("this is the last photo of its Duplicate Group, it is kept")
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
	Skipped    int  `json:"skipped"`    // photos that could not be read
	TooLarge   int  `json:"tooLarge"`   // photos too large for the memory cap
	Generation int  `json:"generation"` // increments each time a scan's results go live
	// SecondsLeft estimates the time left in the running scan, from its speed so far.
	SecondsLeft int `json:"secondsLeft"`
	// DuplicateGroups counts the Duplicate Groups in the live results.
	DuplicateGroups int `json:"duplicateGroups"`
}

// photo is a file found by a scan.
type photo struct {
	path  string
	hash  uint64
	facts Facts
}

// index maps hashes to photo paths, and paths back to their photo.
type index struct {
	byHash map[uint64][]string
	byPath map[string]photo
}

func newIndex() *index {
	return &index{byHash: map[uint64][]string{}, byPath: map[string]photo{}}
}

func (ix *index) add(p photo) {
	ix.remove(p.path)
	ix.byPath[p.path] = p
	ix.byHash[p.hash] = append(ix.byHash[p.hash], p.path)
}

func (ix *index) remove(path string) {
	p, ok := ix.byPath[path]
	if !ok {
		return
	}
	hash := p.hash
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
	photo  photo // only its path is set for a removal
	remove bool
}

// Library is the photo folder being deduplicated, with its current results.
type Library struct {
	root      string
	trash     string
	recursive bool
	hash      Hasher

	hashMu   sync.Mutex // fingerprint one photo at a time, to keep memory low
	deleteMu sync.Mutex // one delete at a time, so a group always keeps a photo

	now func() time.Time

	mu          sync.Mutex
	idx         *index
	status      ScanStatus
	journal     []change // changes made during the running scan
	scanDone    chan struct{}
	progressive bool      // the running scan publishes as it goes (no previous results)
	hashStarted time.Time // when the running scan started fingerprinting
}

func NewLibrary(cfg Config, hasher Hasher) (*Library, error) {
	root, err := filepath.Abs(cfg.Folder)
	if err != nil {
		return nil, err
	}
	lib := &Library{root: root, recursive: cfg.IsRecursive, hash: hasher, idx: newIndex(), now: time.Now}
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

// fingerprint reads a photo into an index entry. The file is stat'ed before it
// is read, so a later change leaves facts that no longer match the file.
func (l *Library) fingerprint(path string) (photo, error) {
	l.hashMu.Lock()
	defer l.hashMu.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		return photo{}, err
	}
	fp, err := l.hash(path)
	if err != nil {
		return photo{}, err
	}
	facts := Facts{Size: info.Size(), ModTime: info.ModTime(), Details: fp.Details}
	return photo{path: path, hash: fp.Hash, facts: facts}, nil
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
	// Without previous results there is nothing to keep showing, so the scan
	// shows Duplicates as it finds them instead of all at the end.
	l.progressive = l.status.Generation == 0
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

	photos := l.listPhotos()
	l.mu.Lock()
	l.status.Total = len(photos)
	l.hashStarted = l.now()
	progressive := l.progressive
	l.mu.Unlock()

	fresh := newIndex()
	add := fresh.add
	if progressive {
		add = func(p photo) {
			l.mu.Lock()
			l.idx.add(p)
			l.mu.Unlock()
		}
	}
	skipped, tooLarge := 0, 0
	for i, path := range photos {
		p, err := l.fingerprint(path)
		switch {
		case err == nil:
			add(p)
		case errors.Is(err, ErrTooLarge):
			tooLarge++
			log.Printf("skip image %s: %v", path, err)
		default:
			skipped++
			log.Printf("skip image %s: %v", path, err)
		}
		l.mu.Lock()
		l.status.Done, l.status.Skipped, l.status.TooLarge = i+1, skipped, tooLarge
		l.mu.Unlock()
	}

	l.publish(fresh)
	log.Printf("scan done: %d images, %d skipped, %d too large", len(photos), skipped, tooLarge)
}

// listPhotos walks the library and returns every photo to fingerprint.
func (l *Library) listPhotos() []string {
	var photos []string
	err := filepath.WalkDir(l.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			log.Printf("skip %s: %v", path, err)
			if d != nil && d.IsDir() && path != l.root {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() && l.skipDir(path) {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() && isImageFile(path) {
			photos = append(photos, path)
		}
		return nil
	})
	if err != nil {
		log.Printf("scan of %s failed: %v", l.root, err)
	}
	return photos
}

// publish replays the changes made during the scan onto its results, then
// makes them the live results.
func (l *Library) publish(fresh *index) {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer func() {
		l.journal = nil
		l.status.Scanning = false
		l.status.Generation++
	}()
	if l.progressive {
		return // results are already live, with every change applied
	}
	for _, c := range l.journal {
		if c.remove {
			fresh.remove(c.photo.path)
		} else {
			fresh.add(c.photo)
		}
	}
	l.idx = fresh
}

// record applies a change to the live results, and to the running scan's results.
func (l *Library) record(c change) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c.remove {
		l.idx.remove(c.photo.path)
	} else {
		l.idx.add(c.photo)
	}
	if l.status.Scanning {
		l.journal = append(l.journal, c)
	}
}

// AddFile fingerprints a new or changed photo.
func (l *Library) AddFile(path string) error {
	p, err := l.fingerprint(path)
	if err != nil {
		l.Forget(path)
		return err
	}
	l.record(change{photo: p})
	return nil
}

// Forget drops a photo that is no longer in the library.
func (l *Library) Forget(path string) {
	l.record(change{photo: photo{path: path}, remove: true})
}

// lookup returns the path of a photo found by the scan. Callers use the
// returned path, never the one they were given, so a request can only ever
// reach files the scan found.
func (l *Library) lookup(path string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, ok := l.idx.byPath[path]
	return p.path, ok
}

// Facts returns the facts of a photo found by the scan.
func (l *Library) Facts(path string) (Facts, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, ok := l.idx.byPath[path]
	return p.facts, ok
}

func (l *Library) indexed(path string) bool {
	_, ok := l.lookup(path)
	return ok
}

// Delete moves a photo to the trash bin, or removes it when there is none.
func (l *Library) Delete(requested string) error {
	path, ok := l.lookup(requested)
	if !ok {
		return ErrNotInLibrary
	}
	l.deleteMu.Lock()
	defer l.deleteMu.Unlock()
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		l.Forget(path)
		return fmt.Errorf("photo no longer exists: %s", path)
	}
	if !l.anotherPhotoExists(path) {
		return fmt.Errorf("%w: %s", ErrLastPhoto, path)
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

// anotherPhotoExists reports whether another photo of the same Duplicate
// Group is still on disk.
func (l *Library) anotherPhotoExists(path string) bool {
	l.mu.Lock()
	p := l.idx.byPath[path]
	others := append([]string(nil), l.idx.byHash[p.hash]...)
	l.mu.Unlock()
	for _, f := range others {
		if f == path {
			continue
		}
		if _, err := os.Stat(f); err == nil {
			return true
		}
	}
	return false
}

// DeleteAllDuplicates keeps the largest existing photo of every Duplicate Group
// (the Keeper) and removes the others. It keeps going after a failure, and
// returns how many photos it removed along with every failure.
func (l *Library) DeleteAllDuplicates() (removed int, err error) {
	var errs []error
	for _, g := range l.Groups() {
		_, others := l.pickKeeper(g.Files)
		for _, f := range others {
			if err := l.Delete(f); err != nil {
				errs = append(errs, err)
				continue
			}
			removed++
		}
	}
	return removed, errors.Join(errs...)
}

// pickKeeper returns the largest existing photo of a group, and the other
// existing photos. Photos that no longer exist are forgotten.
func (l *Library) pickKeeper(files []string) (keeper string, others []string) {
	var keeperSize int64 = -1
	var present []string
	for _, f := range files {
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
	for _, f := range present {
		if f != keeper {
			others = append(others, f)
		}
	}
	return keeper, others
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
	st := l.status
	if st.Scanning && st.Done > 0 && st.Total > st.Done {
		elapsed := l.now().Sub(l.hashStarted)
		left := elapsed * time.Duration(st.Total-st.Done) / time.Duration(st.Done)
		st.SecondsLeft = int(left.Round(time.Second) / time.Second)
	}
	for _, files := range l.idx.byHash {
		if len(files) > 1 {
			st.DuplicateGroups++
		}
	}
	return st
}
