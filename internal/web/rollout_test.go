package web

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
)

func TestDiscoverOnlyReadyPublicPorts(t *testing.T) {
	var phase int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i, g := range rollout {
			if r.URL.Path != "/"+g.Repo+"/releases/latest" {
				continue
			}
			state := atomic.LoadInt32(&phase)
			if state == 0 && i == 1 {
				http.NotFound(w, r)
				return
			}
			rel := ghRelease{Tag: "v1.0", Prerelease: state == 0 && i == 2}
			for j, name := range []string{g.vpk, "cboc-release.json"} {
				if state == 0 && i == 0 && j == 1 {
					continue
				}
				rel.Assets = append(rel.Assets, asset{Name: name, Size: 123, URL: "https://github.com/" + g.Repo + "/releases/download/v1.0/" + name})
			}
			json.NewEncoder(w).Encode(rel)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	a := NewApp("2.3", t.TempDir(), t.TempDir())
	a.st.Catalog = nil
	for i, want := range []int{0, 3, 3} {
		atomic.StoreInt32(&phase, int32(i))
		a.discover(context.Background(), srv.URL+"/")
		if len(a.st.Catalog) != want {
			t.Fatalf("phase %d: %+v", i, a.st.Catalog)
		}
	}
}

func TestCompactGetChecksBothFilesAndReusesCache(t *testing.T) {
	dir := t.TempDir()
	vpkPath := filepath.Join(dir, "game.vpk")
	if err := fakevita.MakeVPK(vpkPath, "MP4V00001", "Mario Party 4", nil); err != nil {
		t.Fatal(err)
	}
	vpk, err := os.ReadFile(vpkPath)
	if err != nil {
		t.Fatal(err)
	}
	meta := []byte(fmt.Sprintf(`{"schemaVersion":1,"titleId":"MP4V00001","package":{"path":"game.vpk","sha256":"%x"},"destinations":{"data":"ux0:data/mp4"}}`, sha256.Sum256(vpk)))
	var gets int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/game.vpk":
			atomic.AddInt32(&gets, 1)
			w.Write(vpk)
		case "/cboc-release.json":
			w.Write(meta)
		default:
			t.Errorf("unnecessary download: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	as := func(n string, b []byte) asset {
		return asset{Name: n, URL: srv.URL + "/" + n, Size: int64(len(b)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(b))}
	}
	rel := ghRelease{Tag: "v1.0", Assets: []asset{as("game-install.zip", nil), as("cboc-release.json", meta), as("game.vpk", vpk)}}
	a := NewApp("2.3", t.TempDir(), t.TempDir())
	for i, want := range []int32{1, 1, 2} {
		if i == 2 {
			bad := append([]byte{}, vpk...)
			bad[0] ^= 1
			if err := os.WriteFile(a.st.Items[0].VPK, bad, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := a.addRelease(context.Background(), rollout[0].Repo, rel); err != nil {
			t.Fatal(err)
		}
		a.bg.Wait()
		it := a.st.Items[0]
		if got := atomic.LoadInt32(&gets); got != want || it.Status != "needs" || it.Unmet().GameID != "GMPE01" {
			t.Fatalf("got %d downloads and status %s", got, it.Status)
		}
	}
	if compactApp(rollout[0].Repo, rel.Assets[1], append(meta, ' '), rel.Assets[2:]) != nil {
		t.Fatal("unverified metadata selected compact path")
	}
}
