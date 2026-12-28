package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

func dropFolder(t *testing.T, s *Server, query string, files map[string][]byte, interrupt bool) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	for name, data := range files {
		meta, _ := json.Marshal(map[string]any{"path": name, "size": len(data), "modified": 1700000000000})
		if err := m.WriteField("meta", string(meta)); err != nil {
			t.Fatal(err)
		}
		f, err := m.CreateFormFile("file", filepath.Base(name))
		if err != nil {
			t.Fatal(err)
		}
		f.Write(data)
	}
	if !interrupt {
		m.Close()
	}
	r := httptest.NewRequest("POST", fmt.Sprintf("/%s/api/upload?folder=Game&count=%d%s", s.Token, len(files), query), &body)
	r.Host = s.Addr
	r.Header.Set("X-Requested-With", "cboc")
	r.Header.Set("Content-Type", m.FormDataContentType())
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestFailedFolderDropsKeepAcceptedFiles(t *testing.T) {
	cache := t.TempDir()
	app := NewApp("test", cache, t.TempDir())
	input := &release.Input{Need: release.Need{ID: "game", Type: release.NeedFiles, Ext: []string{".gba"}}}
	app.st.Items = []*Item{{Release: &release.Release{ID: "app", Inputs: []*release.Input{input}}}}
	s := NewServer(app, nil)
	s.Addr = "127.0.0.1:9999"
	const target = "&item=app&input=game"
	w := dropFolder(t, s, target, map[string][]byte{"Game/test.gba": []byte("accepted")}, false)
	if w.Code != 200 || input.State != "ok" {
		t.Fatalf("valid drop: %s", w.Body)
	}
	accepted := input.Path
	for _, tc := range []struct {
		name, query, path string
		interrupt         bool
	}{
		{"disconnect", target, "Game/test.gba", true},
		{"rejected input", target, "Game/wrong.txt", false},
		{"removed item", "&item=gone&input=game", "Game/test.gba", false},
		{"not a release", "", "Game/test.txt", false},
		{"wrong root", target, "Else/test.gba", false},
		{"nonlocal", target, "Game/../test.gba", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := dropFolder(t, s, tc.query, map[string][]byte{tc.path: []byte("partial")}, tc.interrupt)
			if w.Code != 400 {
				t.Fatalf("expected failed drop, got %d %s", w.Code, w.Body)
			}
			groups, err := os.ReadDir(filepath.Join(cache, "uploads"))
			if err != nil || len(groups) != 1 {
				t.Fatalf("expected only the accepted copy: %v, %v", groups, err)
			}
			got, err := os.ReadFile(filepath.Join(input.Path, "test.gba"))
			if input.State != "ok" || input.Path != accepted || err != nil || string(got) != "accepted" {
				t.Fatalf("previous selection changed: %+v %v", input, err)
			}
		})
	}
}

func TestFolderDropNestedRelease(t *testing.T) {
	p := filepath.Join(t.TempDir(), "game.vpk")
	if err := fakevita.MakeVPK(p, "MSCN00003", "Test", nil); err != nil {
		t.Fatal(err)
	}
	game, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp("test", t.TempDir(), t.TempDir())
	s := NewServer(app, nil)
	s.Addr = "127.0.0.1:9999"
	w := dropFolder(t, s, "", map[string][]byte{"Game/My app/game.vpk": game, "Game/docs/readme.txt": []byte("notes")}, false)
	app.bg.Wait()
	if w.Code != 200 || len(app.st.Items) != 1 {
		t.Fatalf("drop rejected: %s", w.Body)
	}
	st, err := os.Stat(app.st.Items[0].VPK)
	if err != nil || st.ModTime().UnixMilli() != 1700000000000 {
		t.Fatalf("accepted VPK missing or modified: %v, %v", st, err)
	}
}
