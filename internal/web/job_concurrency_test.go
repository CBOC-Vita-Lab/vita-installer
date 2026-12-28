package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/device"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/install"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

func TestShaderJobExclusiveAndCancellable(t *testing.T) {
	// Block the lookup so every overlapping request sees the same job.
	started := make(chan struct{}, 32)
	unblock := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-unblock:
		}
	}))
	old := sharkLatestURL
	sharkLatestURL = server.URL
	a := NewApp("test", t.TempDir(), t.TempDir())
	defer func() {
		close(unblock)
		a.Cancel()
		a.bg.Wait()
		server.Close()
		sharkLatestURL = old
	}()
	a.st.Drive = t.TempDir()
	input := &release.Input{Need: release.Need{ID: "game", Type: release.NeedFile, To: "ux0:data/game.bin"}, State: "skip"}
	a.st.Items = []*Item{{Status: "ready", Release: &release.Release{ID: "app", TitleID: "TEST00001", Inputs: []*release.Input{input}}}}
	gate := make(chan struct{})
	out := make(chan error, 32)
	for i := 0; i < cap(out); i++ {
		go func() { <-gate; out <- a.PrepareShader() }()
	}
	close(gate)
	wins := 0
	for i := 0; i < cap(out); i++ {
		if <-out == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("started %d jobs", wins)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("lookup did not start")
	}
	if err := a.Install(""); err == nil {
		t.Fatal("install overlapped shader job")
	}
	if err := a.Connect(context.Background(), "", ""); err == nil {
		t.Fatal("changed device mid-job")
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); a.Cancel(); a.Snapshot() }()
	}
	wg.Wait()
	waitJob(t, a)
	a.bg.Wait()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelJob != nil || a.st.Job != nil || a.st.Notice != "Stopped." {
		t.Fatal("incomplete cancellation")
	}
	if input.State != "" || a.st.Items[0].Status != "needs" {
		t.Fatal("cancelled shader job didn't restart device checks")
	}
}

func TestLoadReservation(t *testing.T) {
	a := NewApp("test", t.TempDir(), t.TempDir())
	a.st.Drive = t.TempDir()
	a.st.Items = []*Item{{Status: "ready", Release: &release.Release{ID: "app"}}}
	path := filepath.Join(t.TempDir(), "app.vpk")
	if err := fakevita.MakeVPK(path, "TEST00001", "Test", nil); err != nil {
		t.Fatal(err)
	}
	if err := a.beginLoad(); err != nil {
		t.Fatal(err)
	}
	if !a.Busy() || a.Install("") == nil || a.PrepareShader() == nil || a.Add(path) == nil {
		t.Fatal("load lost exclusivity between progress updates")
	}
	a.endLoad()
	if err := a.Add(path + ".missing"); err == nil || a.Busy() {
		t.Fatal("failed load did not release reservation")
	}
	if err := a.Add(path); err != nil {
		t.Fatal(err)
	}
	a.bg.Wait()
	if a.Busy() {
		t.Fatal("successful load did not release reservation")
	}
}

func TestDoneBelongsToOneTarget(t *testing.T) {
	a := NewApp("test", t.TempDir(), t.TempDir())
	a.st.Drive = t.TempDir()
	it := &Item{Status: "done", Result: &install.Result{Steps: []string{"finish in VitaShell"}}, Release: &release.Release{ID: "app"}}
	a.st.Items = []*Item{it}
	if err := a.Connect(context.Background(), "", ""); err != nil {
		t.Fatal(err)
	}
	if it.Status != "done" || it.Result == nil || len(it.Result.Steps) != 1 {
		t.Fatal("USB instructions disappeared on eject")
	}
	a.update(func(s *State) { s.Vita = &device.Vita{Host: "first"} })
	if it.Status != "ready" || it.Result != nil {
		t.Fatal("stale USB install shown on Wi-Fi target")
	}
	it.Status, it.Result, it.Launched = "done", &install.Result{Installed: true}, true
	a.update(func(s *State) { s.Vita = &device.Vita{Host: "second"} })
	if it.Status != "ready" || it.Result != nil || it.Launched {
		t.Fatal("stale result shown on a different Vita")
	}
}

func TestRefreshIgnoresActiveItemAndForgetsOldDevice(t *testing.T) {
	a := NewApp("test", t.TempDir(), t.TempDir())
	a.st.Drive = t.TempDir()
	input := &release.Input{Need: release.Need{ID: "game", Type: release.NeedFile, To: "ux0:data/game.bin"}, State: "skip"}
	it := &Item{Status: "queued", Release: &release.Release{ID: "app", TitleID: "ABCD00001", Inputs: []*release.Input{input}}}
	a.st.Items = []*Item{it}
	a.refreshItems()
	a.bg.Wait()
	if err := a.SetInput("app", "game", ""); err == nil || input.State != "skip" {
		t.Fatal("queued input changed")
	}
	it.Status = "ready"
	if err := a.Connect(context.Background(), "", ""); err != nil {
		t.Fatal(err)
	}
	if input.State != "" || it.Status != "needs" {
		t.Fatalf("old target still satisfies input: %+v", it)
	}
}

func TestInstallUsesQueuedInputs(t *testing.T) {
	a := NewApp("test", t.TempDir(), t.TempDir())
	drive := t.TempDir()
	for _, sub := range []string{"app", "data", "license"} {
		if err := os.Mkdir(filepath.Join(drive, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	a.st.Drive = drive
	for _, title := range []string{"GAME00001", "GAME00002"} {
		path := filepath.Join(t.TempDir(), title+".vpk")
		if err := fakevita.MakeVPK(path, title, title, nil); err != nil {
			t.Fatal(err)
		}
		rs, err := release.Load(path, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		a.st.Items = append(a.st.Items, &Item{Release: rs[0], Status: "ready"})
	}
	first, later := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	for path, contents := range map[string]string{first: "first", later: "later"} {
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	in := &release.Input{Need: release.Need{ID: "file", Type: release.NeedFile, To: "ux0:data/chosen"}, State: "ok", Path: first}
	a.st.Items[1].Inputs = []*release.Input{in}
	if err := a.Install(""); err != nil {
		t.Fatal(err)
	}
	// Simulate a late edit from the page after the queue was captured.
	a.mu.Lock()
	in.Path = later
	a.mu.Unlock()
	a.bg.Wait()
	got, err := os.ReadFile(filepath.Join(drive, "data", "chosen"))
	if err != nil || string(got) != "first" {
		t.Fatalf("queued copy changed: %q %v", got, err)
	}
	if a.st.Job != nil || a.cancelJob != nil {
		t.Fatal("job not released")
	}
}
