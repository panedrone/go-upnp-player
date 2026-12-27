package library

import (
	"bufio"
	"encoding/gob"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/panedrone/go-upnp-player/internal/config"
)

// snapshotFormat is raised when Track or Node change so that an old snapshot must not be read.
const snapshotFormat = 1

// snapshot is the index as the last scan left it, kept on disk so that a start shows the
// library at once and scans the folders behind it (ADR-037). Gob, not JSON: Track hides from
// JSON the fields a stream needs.
type snapshot struct {
	Format   int
	Roots    []string // the folders it was built from
	DSDRate  uint32   // the PCM rate its DSD tracks were built with
	Tracks   []*Track
	Children map[string][]Node
	Top      []Node
}

func snapshotPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, config.AppDir(), "library-index.gob")
}

// LoadSnapshot puts the index of the last scan in place, before the first scan of this
// process. It does nothing when there is none, or when it was built from other folders or
// with another DSD rate. It is not a scan: Status.Scans stays as it is.
func LoadSnapshot(roots []string) {
	scanMu.Lock()
	defer scanMu.Unlock()
	f, err := os.Open(snapshotPath())
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	var s snapshot
	if err := gob.NewDecoder(bufio.NewReaderSize(f, 1<<20)).Decode(&s); err != nil {
		log.Printf("library: index snapshot ignored: %v", err)
		return
	}
	if s.Format != snapshotFormat || s.DSDRate != DSD().Rate || !slices.Equal(s.Roots, roots) {
		return
	}
	idx := &index{tracks: s.Tracks, byID: make(map[string]*Track, len(s.Tracks)), children: s.Children, roots: s.Top}
	if idx.children == nil {
		idx.children = map[string][]Node{}
	}
	for _, t := range idx.tracks {
		idx.byID[t.ID] = t
	}
	mu.Lock()
	cur = idx
	mu.Unlock()
}

// saveSnapshot writes the index a scan has built; nobody changes it after that.
func saveSnapshot(idx *index, roots []string, dsdRate uint32) {
	p := snapshotPath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	tmp := p + ".tmp"
	if err := writeSnapshot(tmp, snapshot{
		Format: snapshotFormat, Roots: roots, DSDRate: dsdRate,
		Tracks: idx.tracks, Children: idx.children, Top: idx.roots,
	}); err != nil {
		log.Printf("library: save index snapshot: %v", err)
		_ = os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		log.Printf("library: save index snapshot: %v", err)
	}
}

func writeSnapshot(path string, s snapshot) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(f, 1<<20)
	err = gob.NewEncoder(w).Encode(s)
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
