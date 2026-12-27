package library

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/panedrone/go-upnp-player/internal/services"
)

// restart forgets the index in memory, as a new process does; the snapshot stays on disk.
func restart() {
	cur = &index{byID: map[string]*Track{}, children: map[string][]Node{}}
}

func TestSnapshotRestoresIndexWithoutScan(t *testing.T) {
	ff := setup(t)
	root := t.TempDir()
	touch(t, root, map[string]string{"album/a.flac": "x", "album/a.cue": twoTracks, "Zed.flac": "x"})
	roots := []string{root}
	Scan(roots)
	before, scansBefore, readsBefore := cur, GetStatus().Scans, ff.reads

	restart()
	LoadSnapshot(roots)
	if !reflect.DeepEqual(before, cur) {
		t.Fatalf("restored index differs: %+v, want %+v", cur, before)
	}
	if ff.reads != readsBefore || GetStatus().Scans != scansBefore {
		t.Fatal("loading the snapshot must not scan")
	}
	// the scan that follows sees what changed on disk
	if err := os.Remove(filepath.Join(root, "Zed.flac")); err != nil {
		t.Fatal(err)
	}
	Scan(roots)
	if got := names(Children(root)); got != "dir:album" {
		t.Fatal(got)
	}
}

func TestSnapshotOfOtherSettingsIsIgnored(t *testing.T) {
	setup(t)
	old := DSD()
	t.Cleanup(func() { SetDSD(old) })
	SetDSD(services.DSDSettings{Rate: 88200})
	root := t.TempDir()
	touch(t, root, map[string]string{"a.flac": "x"})
	Scan([]string{root})

	restart()
	LoadSnapshot([]string{root, t.TempDir()})
	if GetStatus().Tracks != 0 {
		t.Fatal("snapshot of other folders was used")
	}
	SetDSD(services.DSDSettings{Rate: 176400})
	LoadSnapshot([]string{root})
	if GetStatus().Tracks != 0 {
		t.Fatal("snapshot of another DSD rate was used")
	}
	SetDSD(services.DSDSettings{Rate: 88200})
	LoadSnapshot([]string{root})
	if GetStatus().Tracks != 1 {
		t.Fatal("matching snapshot was not used")
	}
	if err := os.WriteFile(snapshotPath(), []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	restart()
	LoadSnapshot([]string{root})
	if GetStatus().Tracks != 0 {
		t.Fatal("corrupt snapshot was used")
	}
}
