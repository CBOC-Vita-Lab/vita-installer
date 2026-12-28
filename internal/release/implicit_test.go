package release

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
)

func writeFixture(t *testing.T, root, rel, body string) string {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGenericVPKExplicitSelection(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "port.vpk")
	if err := fakevita.MakeVPK(p, "PORT00001", "Port", nil); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "data/port/user.txt", "unrelated")
	writeFixture(t, root, ManifestName, `{"titleId":"ELSE00001","vpk":"another.vpk","needs":[{"type":"future"}]}`)
	rs, err := Load(p, t.TempDir())
	if err != nil || len(rs) != 1 || !rs[0].ManualData || rs[0].PreserveBundled || len(rs[0].Copies) != 0 {
		t.Fatalf("unrelated sidecar/files: %+v %v", rs, err)
	}
	writeFixture(t, root, ManifestName, `{"titleId":"PORT00001","vpk":"port.vpk","needs":[{"type":"future"}]}`)
	if _, err := Load(p, t.TempDir()); err == nil {
		t.Fatal("ignored matching invalid manifest")
	}
	writeFixture(t, root, ManifestName, `{"titleId":"PORT00001","vpk":"port.vpk","copy":[]}`)
	rs, err = Load(p, t.TempDir())
	if err != nil || len(rs) != 1 || rs[0].ManualData || rs[0].PreserveBundled || len(rs[0].Copies) > 0 {
		t.Fatalf("manifest must take precedence: %+v %v", rs, err)
	}
}

func TestImplicitBundlePreservation(t *testing.T) {
	root := t.TempDir()
	if err := fakevita.MakeVPK(filepath.Join(root, "port.vpk"), "PORT00001", "Port", nil); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"ux0/data/port/asset", "data/unscoped", "data/cboc-installer/installed/PORT00001.json", "data/port/dup", "ux0/data/port/dup", "ur0/data/plugin", "ux0/app/PORT00001/eboot.bin", "ux0/user/00/savedata/PORT00001/slot", "ux0/tai/config.txt"} {
		writeFixture(t, root, rel, "x")
	}
	writeFixture(t, root, "package.json", `{"build":123,"copy":"abc"}`)
	rs, err := Load(root, t.TempDir())
	if err != nil || len(rs) != 1 {
		t.Fatalf("%v: %v", rs, err)
	}
	r := rs[0]
	if !r.PreserveBundled || r.ManualData || r.Bundled != 1 || len(r.Copies) != 1 || r.Copies[0].Remote != "ux0:data/port/asset" {
		t.Fatalf("unexpected implicit files: %+v", r)
	}
}

func TestSharedDataNotDuplicated(t *testing.T) {
	root := t.TempDir()
	for i, id := range []string{"AAAA00001", "BBBB00001", "CCCC00001"} {
		if err := fakevita.MakeVPK(filepath.Join(root, id+".vpk"), id, []string{"Game A", "Game B", "Game C"}[i], nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"data/gamea/a", "data/BBBB00001/b", "data/shared/textures"} {
		writeFixture(t, root, rel, "x")
	}
	rs, err := Load(root, t.TempDir())
	if err != nil || len(rs) != 3 {
		t.Fatalf("%v %v", rs, err)
	}
	for i, dest := range []string{"ux0:data/gamea/a", "ux0:data/BBBB00001/b", ""} {
		r := rs[i]
		if r.Notes == "" {
			t.Error("ambiguous data skipped without notice")
		}
		if dest == "" {
			if !r.ManualData || len(r.Copies) != 0 {
				t.Errorf("unexpected copies: %+v", r)
			}
		} else if len(r.Copies) != 1 || r.Copies[0].Remote != dest || !r.PreserveBundled {
			t.Errorf("wrong owner: %+v", r)
		}
	}
}

func TestNestedAppsAndChecksums(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bundle/ports/vita/release/one/bin")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := fakevita.MakeVPK(filepath.Join(dir, "game.zip"), "PORT00001", "Port", nil); err != nil {
		t.Fatal(err)
	}
	rs, err := Load(root, t.TempDir())
	if err != nil || len(rs) != 1 || !rs[0].ManualData {
		t.Fatalf("nested app missed: %v %v", rs, err)
	}
	writeFixture(t, root, ManifestName, `{"titleId":"PORT00001","vpk":"bundle/ports/vita/release/one/bin/game.zip","vpkSha256":"bad"}`)
	if _, err := Load(root, t.TempDir()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("nested checksum mismatch bypassed: %v", err)
	}
}

func TestThirdPartyInputHints(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ name, hint string }{{"game.iso", "VPK first"}, {"broken.vpk", "Download"}, {"app.7z", "extract"}, {"music.json", "not a Vita release"}} {
		file := writeFixture(t, dir, c.name, "not an app")
		if _, err := Load(file, t.TempDir()); err == nil || !strings.Contains(err.Error(), c.hint) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	for _, c := range []struct{ name, member, hint string }{{"source.zip", "src/main.c", "source code"}, {"data.zip", "data/assets/texture.bin", "game data"}, {"bad.vpk", "eboot.bin", "param.sfo"}} {
		path := filepath.Join(dir, c.name)
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(file)
		if _, err := z.Create(c.member); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path, t.TempDir()); err == nil || !strings.Contains(err.Error(), c.hint) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestDedupeVersionOrder(t *testing.T) {
	old := &Release{TitleID: "TEST00001", Version: "9.9", ManualData: true}
	newest := &Release{TitleID: "TEST00001", Version: "10.1", ManualData: true}
	if got := dedupe([]*Release{old, newest}); len(got) != 1 || got[0] != newest {
		t.Fatal("wrong numeric version")
	}
}

func TestBadChecksumBlocksRenamedDuplicate(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Port.vpk", "Port (1).vpk"} {
		if err := fakevita.MakeVPK(filepath.Join(dir, name), "PORT00001", "Port", nil); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture(t, dir, ManifestName, `{"vpk":"PORT.vpk","vpkSha256":"bad"}`)
	if r, err := Load(dir, t.TempDir()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("invalid release loaded through duplicate: %+v %v", r, err)
	}
}

func TestSiblingManifest(t *testing.T) {
	root := t.TempDir()
	vpk := filepath.Join(root, "app.vpk")
	if err := fakevita.MakeVPK(vpk, "PORT00001", "Port", nil); err != nil {
		t.Fatal(err)
	}
	sum, err := sha256File(vpk)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "meta/data/unrelated/save", "unrelated")
	for _, id := range []string{`"titleId":"PORT00001"`, `"vpk":"app.vpk"`, `"vpkSha256":"` + sum + `"`} {
		writeFixture(t, root, "meta/"+ManifestName, `{"held":"Hold",`+id+`}`)
		rs, err := Load(root, t.TempDir())
		if err != nil || len(rs) != 1 || rs[0].Held != "Hold" || len(rs[0].Copies) != 0 {
			t.Fatalf("unmatched or misassigned %s: %+v %v", id, rs, err)
		}
	}
	writeFixture(t, root, "meta/"+ManifestName, `{"titleId":"PORT00001","vpk":"app.vpk","vpkSha256":"bad"}`)
	if _, err := Load(root, t.TempDir()); err == nil {
		t.Fatal("bad checksum in sibling folder ignored")
	}
	if err := fakevita.MakeVPK(filepath.Join(root, "other.vpk"), "PORT00001", "Port", nil); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "meta/"+ManifestName, `{"titleId":"PORT00001","held":"Hold"}`)
	if _, err := Load(root, t.TempDir()); err == nil {
		t.Fatal("ambiguous sibling manifest ignored")
	}
	for _, decl := range []string{`{"held":"Hold"}`, `{"vpk":"app.vpk","needs":[{"type":"unsupported"}]}`} {
		writeFixture(t, root, "meta/"+ManifestName, decl)
		if _, err := Load(root, t.TempDir()); err == nil {
			t.Fatal("unresolved sibling manifest ignored")
		}
	}
}

func TestImplicitBundleSkipsUnsupported(t *testing.T) {
	for _, name := range []string{"ur0/data/other/file", "ux0/tai/plugin", "data/game/file.", "data/game /file"} {
		t.Run(name, func(t *testing.T) {
			if filepath.Separator == '\\' && strings.HasPrefix(name, "data/") {
				t.Skip("Windows normalizes trailing spaces and dots")
			}
			dir := t.TempDir()
			if err := fakevita.MakeVPK(filepath.Join(dir, "port.vpk"), "PORT00001", "Port", nil); err != nil {
				t.Fatal(err)
			}
			writeFixture(t, dir, name, "extra")
			rs, err := Load(dir, t.TempDir())
			if err != nil || len(rs) != 1 || rs[0].Notes == "" || !rs[0].ManualData || len(rs[0].Copies) > 0 {
				t.Fatalf("%s copied or silently skipped: %+v %v", name, rs, err)
			}
		})
	}
}
