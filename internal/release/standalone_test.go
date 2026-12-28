package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
)

func TestStandaloneRecipes(t *testing.T) {
	for _, tt := range []struct {
		id, dest, game, kind string
		revision             int
	}{
		{"SMGV00001", "ux0:data/smg/game", "RMGE01", NeedWiiDisc, 0},
		{"MSCN00003", "ux0:data/mscharged/game", "R4QE01", NeedWiiDisc, 1},
		{"MLHD00001", "ux0:data/melee-hd/game", "GALE01", NeedGCDisc, 2},
	} {
		t.Run(tt.id, func(t *testing.T) {
			dir := t.TempDir()
			vpk := filepath.Join(dir, "renamed.vpk")
			if err := fakevita.MakeVPK(vpk, tt.id, "Port", nil); err != nil {
				t.Fatal(err)
			}
			for _, p := range []string{vpk, dir} {
				rs, err := Load(p, t.TempDir())
				if err != nil || len(rs) != 1 {
					t.Fatalf("load %s: %v", p, err)
				}
				r := rs[0]
				game := r.Unmet()
				if game == nil || game.ID != "game" || game.Type != tt.kind || game.To != tt.dest || game.GameID != tt.game || game.Revision == nil || *game.Revision != tt.revision {
					t.Fatalf("missing/wrong game input: %+v", game)
				}
				if tt.game == "RMGE01" && (len(game.Prepare) != 1 || game.Prepare[0].Step != "galaxy") {
					t.Fatal("missing Galaxy conversion")
				}
				if tt.game == "R4QE01" && len(game.Verify["sys/main.dol"]) != 64 {
					t.Fatal("missing Strikers verification")
				}
				if len(r.Inputs) < 2 || r.Inputs[1].Type != NeedShader || r.Inputs[1].Optional {
					t.Fatal("missing required shader")
				}
				if tt.kind == NeedWiiDisc && (len(r.Inputs) != 3 || !r.Inputs[2].Optional || r.Inputs[2].Magic != hdPackMagic) {
					t.Fatal("missing HD pack")
				}
			}
		})
	}
}

func TestStandaloneRespectsMetadata(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "Galaxy-Vita.vpk")
	if err := fakevita.MakeVPK(file, "SMGV00001", "Galaxy", nil); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, ManifestName)
	if err := os.WriteFile(manifest, []byte(`{"titleId":"SMGV00001","vpk":"Galaxy-Vita.vpk","held":"Not ready","needs":[]}`), 0644); err != nil {
		t.Fatal(err)
	}
	rs, err := Load(file, t.TempDir())
	if err != nil || len(rs) != 1 || rs[0].Held != "Not ready" || rs[0].Unmet() != nil {
		t.Fatalf("explicit manifest not respected: %+v %v", rs, err)
	}
	if err := os.WriteFile(manifest, []byte(`{"titleId":"SMGV00001","vpk":"Galaxy-Vita.vpk","vpkSha256":"`+strings.Repeat("0", 64)+`"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(file, t.TempDir()); err == nil {
		t.Fatal("a failed integrity check became a bare app")
	}
}

func TestMeleeLegacyInput(t *testing.T) {
	m, err := ParseManifest([]byte(`{"titleId":"MLHD00001","requiredInputs":[{"id":"game","kind":"melee-disc"}],"destinations":{"data":"ux0:data/melee-hd/game"}}`))
	if err != nil || len(m.Needs) != 1 || m.Needs[0].GameID != "GALE01" || m.Needs[0].Revision == nil || *m.Needs[0].Revision != 2 {
		t.Fatalf("missing USA 1.02 disc: %+v %v", m, err)
	}
	if _, err = ParseManifest([]byte(`{"requiredInputs":[{"kind":"future-game-disc"}]}`)); err == nil {
		t.Fatal("silently skipped unknown mandatory input")
	}
}

func TestStandaloneNextToOtherFiles(t *testing.T) {
	dir := t.TempDir()
	vpk := filepath.Join(dir, "Galaxy.vpk")
	if err := fakevita.MakeVPK(vpk, "SMGV00001", "Galaxy", nil); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, ManifestName)
	if err := os.WriteFile(manifest, []byte(`{"titleId":"MLHD00001","vpk":"Melee-HD-Vita.vpk"}`), 0644); err != nil {
		t.Fatal(err)
	}
	rs, err := Load(vpk, t.TempDir())
	if err != nil || len(rs) != 1 || rs[0].Unmet() == nil || rs[0].Unmet().GameID != "RMGE01" {
		t.Fatalf("wrong sidecar: %v %v", rs, err)
	}
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "ux0", "data"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ux0", "data", "save"), []byte("save"), 0644); err != nil {
		t.Fatal(err)
	}
	rs, err = Load(dir, t.TempDir())
	if err != nil || len(rs) != 1 || len(rs[0].Copies) != 0 || rs[0].Notes == "" {
		t.Fatalf("silent or unsafe data handling: %v %v", rs, err)
	}
}
