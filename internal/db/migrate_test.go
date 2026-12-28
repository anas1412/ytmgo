package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"ytmgo/internal/queue"
)

func seedLegacy(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(t.TempDir(), "live.db")
	d, err := openAt(live)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SaveQueue([]queue.Track{{ID: "abc", Title: "Kept", Artist: "Someone"}}, 0, false, false, false); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		b, err := os.ReadFile(live + suffix)
		if err != nil {
			continue
		}
		if err := os.WriteFile(path+suffix, b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	d.DB.Close()

	if fi, err := os.Stat(path + "-wal"); err != nil || fi.Size() == 0 {
		t.Fatalf("seed did not leave a populated -wal; the migration test would prove nothing")
	}
}

func TestMigrateKeepsTheDatabase(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, ".config", "ytmgo", "ytmgo.db")
	newPath := filepath.Join(root, ".local", "share", "ytmgo", "ytmgo.db")
	seedLegacy(t, oldPath)
	if err := os.MkdirAll(filepath.Dir(newPath), 0755); err != nil {
		t.Fatal(err)
	}

	if err := migrateLegacyDB(oldPath, newPath); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Errorf("the old database is still there")
	}

	d, err := openAt(newPath)
	if err != nil {
		t.Fatalf("open migrated: %v", err)
	}
	defer d.DB.Close()
	tracks, _, _, _, err := d.LoadQueue()
	if err != nil {
		t.Fatalf("load queue: %v", err)
	}
	if len(tracks) != 1 || tracks[0].Title != "Kept" {
		t.Errorf("migrated queue is %+v, want the one seeded track", tracks)
	}
}

func TestMigrateLeavesNothingBehind(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "old", "ytmgo.db")
	newPath := filepath.Join(root, "new", "ytmgo.db")
	seedLegacy(t, oldPath)
	if err := os.MkdirAll(filepath.Dir(newPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyDB(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(oldPath + suffix); !os.IsNotExist(err) {
			t.Errorf("%s survived the migration", filepath.Base(oldPath+suffix))
		}
	}
}

func TestMigrateWillNotOverwrite(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "old", "ytmgo.db")
	newPath := filepath.Join(root, "new", "ytmgo.db")
	seedLegacy(t, oldPath)

	if err := os.MkdirAll(filepath.Dir(newPath), 0755); err != nil {
		t.Fatal(err)
	}
	d, err := openAt(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SaveQueue([]queue.Track{{ID: "xyz", Title: "Current"}}, 0, false, false, false); err != nil {
		t.Fatal(err)
	}
	d.DB.Close()

	if err := migrateLegacyDB(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	d2, err := openAt(newPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.DB.Close()
	tracks, _, _, _, err := d2.LoadQueue()
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 1 || tracks[0].Title != "Current" {
		t.Errorf("migration overwrote the newer database: got %+v", tracks)
	}
}

func TestMigrateOnFreshInstall(t *testing.T) {
	root := t.TempDir()
	if err := migrateLegacyDB(filepath.Join(root, "nope", "ytmgo.db"), filepath.Join(root, "new", "ytmgo.db")); err != nil {
		t.Errorf("a fresh install should not fail: %v", err)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "old", "ytmgo.db")
	newPath := filepath.Join(root, "new", "ytmgo.db")
	seedLegacy(t, oldPath)
	if err := os.MkdirAll(filepath.Dir(newPath), 0755); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if err := migrateLegacyDB(oldPath, newPath); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	if _, err := sql.Open("sqlite", newPath); err != nil {
		t.Fatal(err)
	}
}

func TestPaneVisibilityRoundTrips(t *testing.T) {
	d, err := openAt(filepath.Join(t.TempDir(), "ytmgo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.DB.Close()

	got, err := d.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !got.VisualizerOn || !got.LyricsOn {
		t.Errorf("a new install starts with visualizer=%v lyrics=%v, want both on",
			got.VisualizerOn, got.LyricsOn)
	}

	for _, c := range []struct{ viz, lyr bool }{
		{false, false}, {true, false}, {false, true}, {true, true},
	} {
		got.VisualizerOn, got.LyricsOn = c.viz, c.lyr
		if err := d.SaveSettings(got); err != nil {
			t.Fatal(err)
		}
		back, err := d.LoadSettings()
		if err != nil {
			t.Fatal(err)
		}
		if back.VisualizerOn != c.viz || back.LyricsOn != c.lyr {
			t.Errorf("saved visualizer=%v lyrics=%v, loaded %v/%v",
				c.viz, c.lyr, back.VisualizerOn, back.LyricsOn)
		}
	}
}
