package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/device"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
)

func TestLostPromotionReply(t *testing.T) {
	rel, dir := makeRelease(t, true)
	r := load(t, rel)
	AutoFind(r)
	v, err := fakevita.Start(filepath.Join(dir, "vita"), true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	v.DropPROMReply = true
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	_, err = Run(ctx, r, Options{Vita: &device.Vita{Host: "127.0.0.1", Port: v.Port()}, Cache: t.TempDir()})
	mustFile(t, v.Root, "ux0/app/MYGM00001/eboot.bin")
	if err == nil || !strings.Contains(err.Error(), "LiveArea") || ctx.Err() != nil {
		t.Fatalf("expected prompt guidance to check LiveArea, got %v (context: %v)", err, ctx.Err())
	}
	if got := strings.Count(strings.Join(v.Commands(), " "), "PROM"); got != 1 {
		t.Fatalf("sent PROM %d times after losing the reply", got)
	}
	if _, err := os.Stat(filepath.Join(v.Root, "ux0/data/cboc-installer/installed/MYGM00001.json")); !os.IsNotExist(err) {
		t.Fatal("unconfirmed installation must not be recorded as complete")
	}
}

func TestManualFallbackPreservesPlayerVPK(t *testing.T) {
	rel, dir := makeRelease(t, true)
	r := load(t, rel)
	AutoFind(r)
	v, err := fakevita.Start(filepath.Join(dir, "vita"), false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	playerVPK := filepath.Join(v.Root, "ux0/VPK/My-Game.vpk")
	if err := os.MkdirAll(filepath.Dir(playerVPK), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(playerVPK, []byte("player copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), r, Options{Vita: &device.Vita{Host: "127.0.0.1", Port: v.Port()}, Cache: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if res.Installed || !strings.Contains(strings.Join(res.Steps, " "), Staging+"/MYGM00001.vpk") {
		t.Fatalf("incorrect manual fallback: %+v", res)
	}
	mustFile(t, v.Root, "ux0/data/cboc-installer/MYGM00001.vpk")
	if b, err := os.ReadFile(playerVPK); err != nil || string(b) != "player copy" {
		t.Fatalf("existing VPK changed: %v, %d bytes", err, len(b))
	}
}

// The primary worker finishes before an extra connection reports a refusal.
type lateRefusal struct {
	target
	started chan struct{}
	sent    int32
}

func (*lateRefusal) workers() int { return 2 }
func (t *lateRefusal) put(_ context.Context, w int, _, _ string, _ func(int64)) error {
	if w == 1 {
		close(t.started)
		time.Sleep(50 * time.Millisecond)
		return errors.New("connection refused")
	}
	<-t.started
	atomic.AddInt32(&t.sent, 1)
	return nil
}

func TestLateWorkerRefusalDoesNotSkipFiles(t *testing.T) {
	dst := &lateRefusal{started: make(chan struct{})}
	if err := send(context.Background(), dst, []item{{remote: "a"}, {remote: "b"}}, func(Progress) {}); err != nil {
		t.Fatal(err)
	}
	if dst.sent != 2 {
		t.Fatalf("reported success after sending %d of 2 files", dst.sent)
	}
}

func TestFailedUpdateDoesNotTrustOldFileHashes(t *testing.T) {
	rel, dir := makeRelease(t, true)
	root := filepath.Join(dir, "vita")
	run := func(value string, ack bool) {
		if err := os.WriteFile(filepath.Join(rel, "data", "mygame", "config.ini"), []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
		r := load(t, rel)
		AutoFind(r)
		v, err := fakevita.Start(root, true, false)
		if err != nil {
			t.Fatal(err)
		}
		defer v.Close()
		v.DropPROMReply = !ack
		res, err := Run(context.Background(), r, Options{Vita: &device.Vita{Host: "127.0.0.1", Port: v.Port()}, Cache: t.TempDir()})
		if (err == nil) != ack || ack && !res.Installed {
			t.Fatalf("install: %v %v", res, err)
		}
		b, err := os.ReadFile(filepath.Join(root, "ux0/data/mygame/config.ini"))
		if err != nil || string(b) != value {
			t.Fatalf("wanted %q, got %q, %v", value, b, err)
		}
	}
	run("speed=fast", true)
	run("speed=slow", false)
	run("speed=fast", true)
}
