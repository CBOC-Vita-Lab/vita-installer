package release

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
)

func TestLaunchInputs(t *testing.T) {
	for _, tt := range []struct {
		id, game, dest string
		shader         bool
	}{
		{"MP4V00001", "GMPE01", "ux0:data/mp4", true},
		{"MP5V00001", "GP5E01", "ux0:data/mp5", true},
		{"NHL300001", "58410975", "ux0:data/nhl3on3/game", false},
	} {
		t.Run(tt.id, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "renamed.vpk")
			if err := fakevita.MakeVPK(file, tt.id, "Port", map[string][]byte{"eboot.bin": []byte("libshacccg")}); err != nil {
				t.Fatal(err)
			}
			for _, mode := range []string{"bare", "package", "release"} {
				if mode == "package" {
					m := fmt.Sprintf(`{"schemaVersion":1,"titleId":%q,"package":{"path":"renamed.vpk"},"destinations":{"data":%q},"protectedPaths":["ux0:data/save"]}`, tt.id, tt.dest)
					if err := os.WriteFile(filepath.Join(dir, "cboc-release.json"), []byte(m), 0600); err != nil {
						t.Fatal(err)
					}
				}
				path := file
				if mode == "release" {
					path = dir
				}
				rs, err := Load(path, t.TempDir())
				if err != nil || len(rs) != 1 {
					t.Fatalf("%s: %v", mode, err)
				}
				r := rs[0]
				n := r.Unmet()
				if n == nil || n.GameID != tt.game || n.To != tt.dest || n.Optional {
					t.Errorf("%s: missing game: %+v", mode, n)
					continue
				}
				if tt.shader && (len(r.Inputs) != 2 || r.Inputs[1].Type != NeedShader || r.Inputs[1].Optional) {
					t.Errorf("%s: shader missing", mode)
				}
				if !tt.shader && len(r.Inputs) != 1 {
					t.Errorf("%s: extra requirement", mode)
				}
				if mode != "bare" && !r.IsKept("ux0:data/save/test") {
					t.Error("lost protected paths")
				}
			}
		})
	}
}
