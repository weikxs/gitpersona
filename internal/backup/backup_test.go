package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var fixedTime = time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)

func TestSnapshotCopiesExistingFilesAndRecordsMissingOnes(t *testing.T) {
	work := t.TempDir()
	existing := filepath.Join(work, "gitconfig")
	missing := filepath.Join(work, "not-yet.gitconfig")
	if err := os.WriteFile(existing, []byte("[user]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(work, "backups")

	dir, err := SnapshotFor(root, fixedTime, "", []string{existing, missing})
	if err != nil {
		t.Fatalf("Snapshot() error: %v", err)
	}

	if filepath.Dir(dir) != root || filepath.Base(dir) != "20260102T030405.000000006Z" {
		t.Errorf("snapshot dir = %s, want a UTC timestamp under %s", dir, root)
	}
	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatalf("ReadManifest() error: %v", err)
	}
	if len(m.Entries) != 2 {
		t.Fatalf("manifest has %d entries, want 2", len(m.Entries))
	}
	saved := m.Entries[0]
	if saved.Path != existing || !saved.Existed {
		t.Errorf("first entry = %+v, want the existing file", saved)
	}
	copied, err := os.ReadFile(filepath.Join(dir, saved.Stored))
	if err != nil || string(copied) != "[user]\n" {
		t.Errorf("stored copy = %q, %v", copied, err)
	}
	if absent := m.Entries[1]; absent.Path != missing || absent.Existed || absent.Stored != "" {
		t.Errorf("second entry = %+v, want a record that the file did not exist", absent)
	}
	assertPerm(t, dir, 0o700)
	assertPerm(t, filepath.Join(dir, saved.Stored), 0o600)
	if !m.Created.Equal(fixedTime) {
		t.Errorf("manifest created = %v, want %v", m.Created, fixedTime)
	}
}

func TestSnapshotWithTheSameTimestampUsesANewDirectory(t *testing.T) {
	root := t.TempDir()
	first, err := SnapshotFor(root, fixedTime, "", nil)
	if err != nil {
		t.Fatal(err)
	}

	second, err := SnapshotFor(root, fixedTime, "", nil)

	if err != nil || second == first || filepath.Base(second) != filepath.Base(first)+"-2" {
		t.Fatalf("second Snapshot() = %s, %v; want %s-2", second, err, first)
	}
}

func TestSnapshotFailsWhenRootIsAFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(root, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := SnapshotFor(root, fixedTime, "", nil); err == nil {
		t.Fatal("Snapshot() under a regular file succeeded, want an error")
	}
}

func TestSnapshotFailsWhenAFileCannotBeRead(t *testing.T) {
	work := t.TempDir()
	dirInsteadOfFile := filepath.Join(work, "a-directory")
	if err := os.Mkdir(dirInsteadOfFile, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := SnapshotFor(filepath.Join(work, "backups"), fixedTime, "", []string{dirInsteadOfFile}); err == nil {
		t.Fatal("Snapshot() of a directory succeeded, want an error")
	}
}

func TestReadManifestMissing(t *testing.T) {
	if _, err := ReadManifest(t.TempDir()); err == nil {
		t.Fatal("ReadManifest() of an empty directory succeeded, want an error")
	}
}

func assertPerm(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", filepath.Base(path), got, want)
	}
}

func TestSnapshotFailsWhenAFileIsUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read any file")
	}
	work := t.TempDir()
	secret := filepath.Join(work, "unreadable")
	if err := os.WriteFile(secret, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}

	if _, err := SnapshotFor(filepath.Join(work, "backups"), fixedTime, "", []string{secret}); err == nil {
		t.Fatal("Snapshot() of an unreadable file succeeded, want an error")
	}
}

func TestReadManifestRejectsCorruptManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := ReadManifest(dir); err == nil {
		t.Fatal("ReadManifest() of corrupt JSON succeeded, want an error")
	}
}

func TestPruneKeepsOnlyTheNewestSnapshots(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 5; i++ {
		if _, err := SnapshotFor(root, fixedTime.Add(time.Duration(i)*time.Second), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "not-a-snapshot.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := PruneKeeping(root, 2, nil); err != nil {
		t.Fatalf("PruneKeeping() error: %v", err)
	}

	entries, _ := os.ReadDir(root)
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	if len(dirs) != 3 || dirs[0] != "20260102T030405.000000006Z" || dirs[1] != "20260102T030408.000000006Z" || dirs[2] != "20260102T030409.000000006Z" {
		t.Fatalf("after PruneKeeping(2, nil) snapshots = %v, want the oldest plus the two newest", dirs)
	}
	if _, err := os.Stat(filepath.Join(root, "not-a-snapshot.txt")); err != nil {
		t.Fatal("PruneKeeping() removed a file that is not a snapshot")
	}
}

func TestPruneMissingRootIsNoOp(t *testing.T) {
	if err := PruneKeeping(filepath.Join(t.TempDir(), "absent"), 2, nil); err != nil {
		t.Fatalf("PruneKeeping() of a missing directory = %v", err)
	}
}

func TestRestoreRecreatesFilesWithTheirModesAndRemovesNewOnes(t *testing.T) {
	work := t.TempDir()
	kept := filepath.Join(work, "gitconfig")
	created := filepath.Join(work, "rules.gitconfig")
	if err := os.WriteFile(kept, []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snapshot, err := SnapshotFor(filepath.Join(work, "backups"), fixedTime, "", []string{kept, created})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(created, []byte("generated\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Restore(snapshot); err != nil {
		t.Fatalf("Restore() error: %v", err)
	}

	if got, _ := os.ReadFile(kept); string(got) != "original\n" {
		t.Errorf("restored content = %q", got)
	}
	assertPerm(t, kept, 0o644)
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Errorf("file that did not exist before was not removed (err=%v)", err)
	}
}

func TestListNewestFirst(t *testing.T) {
	root := t.TempDir()
	older, _ := SnapshotFor(root, fixedTime, "", nil)
	newer, _ := SnapshotFor(root, fixedTime.Add(time.Hour), "", nil)

	got, err := List(root)

	if err != nil || len(got) != 2 || got[0].Dir != newer || got[1].Dir != older {
		t.Fatalf("List() = %+v, %v; want newest first", got, err)
	}
}

func TestPruneKeepsTheOldestSnapshot(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 5; i++ {
		if _, err := SnapshotFor(root, fixedTime.Add(time.Duration(i)*time.Second), "", nil); err != nil {
			t.Fatal(err)
		}
	}

	if err := PruneKeeping(root, 2, nil); err != nil {
		t.Fatal(err)
	}

	entries, _ := os.ReadDir(root)
	if len(entries) != 3 || entries[0].Name() != "20260102T030405.000000006Z" {
		t.Fatalf("after PruneKeeping(2, nil) = %v; want the oldest (state before GitPersona) plus the 2 newest", entries)
	}
}

func TestSnapshotRecordsWhichCommandMadeIt(t *testing.T) {
	dir, err := SnapshotFor(t.TempDir(), fixedTime, "use personal", nil)
	if err != nil {
		t.Fatal(err)
	}

	if m, _ := ReadManifest(dir); m.Command != "use personal" {
		t.Fatalf("manifest command = %q", m.Command)
	}
}

func TestPruneKeepingKeepsTheChosenSnapshotsAndIgnoresOtherFolders(t *testing.T) {
	root := t.TempDir()
	var dirs []string
	for i := range 6 {
		dir, err := SnapshotFor(root, fixedTime.Add(time.Duration(i)*time.Second), "", nil)
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, dir)
	}
	notes := filepath.Join(root, "0-notes")
	if err := os.Mkdir(notes, 0o700); err != nil {
		t.Fatal(err)
	}

	err := PruneKeeping(root, 2, func(dir string) bool { return dir == dirs[2] })

	if err != nil {
		t.Fatal(err)
	}
	for i, dir := range dirs {
		_, statErr := os.Stat(dir)
		if kept := statErr == nil; kept != (i == 0 || i == 2 || i >= 4) {
			t.Errorf("snapshot %d kept = %v", i, kept)
		}
	}
	if _, err := os.Stat(notes); err != nil {
		t.Errorf("a folder without a manifest was removed: %v", err)
	}
}
