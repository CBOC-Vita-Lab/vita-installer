package install

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

func TestInstalledDiscChecks(t *testing.T) {
	fs := driveFiles{&driveTarget{root: t.TempDir()}}
	write := func(name, content string) {
		p, err := fs.d.local(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	g := &release.Input{Need: release.Need{Type: release.NeedWiiDisc, GameID: "RMGE01", To: "ux0:data/smg/game", Prepare: []release.Step{{Step: "galaxy"}}}}
	write(g.To+"/"+markerName, PreparedTag(g))
	if inPlace(fs, g, true) {
		t.Fatal("stale marker hid a missing game")
	}
	write(g.To+"/sys/fst.bin", "fst")
	write(g.To+"/files/test", "test")
	if !inPlace(fs, g, true) {
		t.Fatal("already prepared Galaxy was not recognised")
	}
	rev := 2
	m := &release.Input{Need: release.Need{Type: release.NeedGCDisc, GameID: "GALE01", To: "ux0:data/melee-hd/game", Revision: &rev}}
	write(m.To+"/files/test", "test")
	for _, r := range []byte{0, 1, 2} {
		write(m.To+"/sys/boot.bin", "GALE01\x00"+string([]byte{r}))
		if inPlace(fs, m, true) != (r == 2) {
			t.Errorf("incorrect skip for revision %d", r)
		}
	}
}

func TestSegaFolderIgnoresMarkdown(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Read me"), 0644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "cart.MD")
	if err := os.WriteFile(path, append(make([]byte, 256), "SEGA GENESIS"...), 0644); err != nil {
		t.Fatal(err)
	}
	got := listFiles(dir, []string{".md", ".gen"})
	if len(got) != 1 || got[0] != path {
		t.Fatalf("wanted only cartridge, got %v", got)
	}
}
