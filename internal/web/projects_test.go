package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
)

func TestChooseThirdPartyRelease(t *testing.T) {
	const repo = "ExampleDev/TwoGames"
	if normalizeLink(" ExampleDev/TwoGames ") != "https://github.com/"+repo || normalizeLink("github.com/"+repo+"/releases") != "https://github.com/"+repo+"/releases" {
		t.Fatal("project name not recognized")
	}
	tmp := t.TempDir()
	if err := fakevita.MakeVPK(filepath.Join(tmp, "one.vpk"), "TEST00001", "First", nil); err != nil {
		t.Fatal(err)
	}
	if err := fakevita.MakeVPK(filepath.Join(tmp, "two.vpk"), "TEST00002", "Second", nil); err != nil {
		t.Fatal(err)
	}
	var downloads int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/two.vpk" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		atomic.AddInt32(&downloads, 1)
		http.ServeFile(w, r, filepath.Join(tmp, "two.vpk"))
	}))
	defer srv.Close()
	a := NewApp("test", t.TempDir(), t.TempDir())
	rel := ghRelease{Tag: "v1.0"}
	for _, name := range []string{"one.vpk", "two.vpk", "source-code.zip", "README.txt"} {
		rel.Assets = append(rel.Assets, asset{Name: name, Size: 456, URL: srv.URL + "/" + name})
	}
	ctx := context.Background()
	data, err := a.openProject(ctx, repo, rel)
	if err != nil || data == nil || len(data["choices"].([]asset)) != 2 || atomic.LoadInt32(&downloads) != 0 {
		t.Fatalf("missing choices: %v %v", data, err)
	}
	if err := a.chooseRelease(ctx, repo, "old", "two.vpk"); err == nil {
		t.Fatal("allowed stale selection")
	}
	if err := a.chooseRelease(ctx, repo, rel.Tag, "two.vpk"); err != nil {
		t.Fatal(err)
	}
	a.bg.Wait()
	if len(a.st.Items) != 1 || a.st.Items[0].TitleID != "TEST00002" || !a.st.Items[0].ManualData || len(a.st.Recent) != 1 || a.st.Recent[0].Repo != repo {
		t.Fatal("incorrect item or recent list")
	}
	if err := a.chooseRelease(ctx, repo, rel.Tag, "two.vpk"); err == nil {
		t.Fatal("allowed duplicate selection")
	}
	if atomic.LoadInt32(&downloads) != 1 {
		t.Fatal("incorrect number of downloads")
	}
	if _, err := os.Stat(a.st.Items[0].VPK); err != nil {
		t.Fatal(err)
	}
}
