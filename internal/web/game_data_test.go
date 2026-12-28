package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
)

func dataVPK(t *testing.T, a *App, title string, manifest bool) *Item {
	t.Helper()
	folder := t.TempDir()
	vpk := filepath.Join(folder, "App.vpk")
	if err := fakevita.MakeVPK(vpk, title, title, nil); err != nil {
		t.Fatal(err)
	}
	if manifest {
		err := os.WriteFile(filepath.Join(folder, "vita-install.json"), []byte(`{"vpk":"App.vpk","needs":[]}`), 0600)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Add(vpk); err != nil {
		t.Fatal(err)
	}
	a.bg.Wait()
	return a.st.Items[len(a.st.Items)-1]
}

func TestGameDataSelection(t *testing.T) {
	a := NewApp("test", t.TempDir(), t.TempDir())
	app := dataVPK(t, a, "GENR00001", false)
	other := dataVPK(t, a, "GENR00002", false)
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, ".hidden"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"level.bin", ".private", ".hidden/ignored"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("level"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Creating links may require elevated privileges on Windows.
	_ = os.Symlink(filepath.Join(folder, "level.bin"), filepath.Join(folder, "link"))
	_ = os.Symlink(filepath.Join(folder, ".hidden"), filepath.Join(folder, "linked-dir"))
	if err := a.SetGameData(app.ID, folder, "My-Game"); err != nil {
		t.Fatal(err)
	}
	got := app.GameData
	if got == nil || got.Files != 1 || got.Bytes != 5 || got.Destination != "ux0:data/My-Game" || got.Folder != filepath.Base(folder) || other.GameData != nil {
		t.Fatalf("wrong selection: %+v", got)
	}
	state := a.Snapshot()
	var shown struct {
		Items []struct {
			GameData *GameData `json:"gameData"`
		} `json:"items"`
	}
	if err := json.Unmarshal(state, &shown); err != nil || len(shown.Items) != 2 || shown.Items[0].GameData == nil ||
		shown.Items[0].GameData.Bytes != 5 || shown.Items[0].GameData.Files != 1 || strings.Contains(string(state), "level.bin") {
		t.Fatal("bad game data summary or exposed file inventory")
	}
	for _, dest := range []string{".", "..", "./foo", "my/game", "x\\y", "ux0:data/name", "ur0:app", "CBoc-installer", "cboc-installer.", "bad\nname", "bad "} {
		if err := a.SetGameData(app.ID, folder, dest); err == nil || app.GameData != got {
			t.Errorf("invalid destination %q changed the selection", dest)
		}
	}
	if err := a.SetGameData(app.ID, t.TempDir(), "mygame"); err == nil || app.GameData != got {
		t.Error("empty selection replaced valid selection")
	}
	if err := a.SetGameData(app.ID, filepath.Join(folder, "level.bin"), "other"); err == nil {
		t.Error("accepted non-folder")
	}
	link := filepath.Join(t.TempDir(), "linked-root")
	if err := os.Symlink(folder, link); err == nil {
		if err := a.SetGameData(app.ID, link, "other"); err == nil || app.GameData != got {
			t.Fatal("accepted symbolic link as selection root")
		}
	}
	if err := a.SetGameData(app.ID, folder, ""); err != nil || app.GameData.Destination != "ux0:data/"+filepath.Base(folder) {
		t.Fatalf("expected folder basename as destination: %v", err)
	}
	canonical, err := filepath.EvalSymlinks(folder)
	if err != nil || app.GameData.root != canonical || app.GameData.inventory[0].Local != filepath.Join(canonical, "level.bin") {
		t.Fatal("missing canonical folder identity")
	}
	if err := a.SetGameData(app.ID, "", ""); err != nil || app.GameData != nil {
		t.Fatalf("could not detach selection: %v", err)
	}
	if _, err := os.Stat(filepath.Join(folder, "level.bin")); err != nil {
		t.Fatal("detach changed the source folder")
	}
}

func TestGameDataRequiresStandalone(t *testing.T) {
	a := NewApp("test", t.TempDir(), t.TempDir())
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "a"), []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, app := range []*Item{dataVPK(t, a, "SMGV00001", false), dataVPK(t, a, "FOLD00002", true)} {
		if err := a.SetGameData(app.ID, data, "game"); err == nil || app.GameData != nil {
			t.Errorf("accepted data for %s", app.TitleID)
		}
	}
}

func TestGameDataInstallPreservesPlayerFiles(t *testing.T) {
	a := NewApp("test", t.TempDir(), t.TempDir())
	drive, folder := t.TempDir(), t.TempDir()
	for _, p := range []string{"app", "license", "data/game/save"} {
		if err := os.MkdirAll(filepath.Join(drive, p), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, sub := range []string{"save", "levels"} {
		if err := os.MkdirAll(filepath.Join(folder, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"config.ini", "save/slot1.sav", "levels/intro.bin"} {
		if err := os.WriteFile(filepath.Join(folder, p), []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
		if p != "levels/intro.bin" {
			if err := os.WriteFile(filepath.Join(drive, "data/game", p), []byte("player"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	a.st.Drive = drive
	app := dataVPK(t, a, "GENR00001", false)
	if err := a.SetGameData(app.ID, folder, "game"); err != nil {
		t.Fatal(err)
	}
	if err := a.Install(app.ID); err != nil {
		t.Fatal(err)
	}
	a.bg.Wait()
	if app.Status != "done" {
		t.Fatal(app.Error)
	}
	if app.Result == nil || app.Result.Skipped < 2 {
		t.Fatal("did not skip existing game data")
	}
	for p, want := range map[string]string{"config.ini": "player", "save/slot1.sav": "player", "levels/intro.bin": "new"} {
		got, err := os.ReadFile(filepath.Join(drive, "data/game", p))
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, error %v", p, got, err)
		}
	}
}
