package install

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

func TestPortImageStaging(t *testing.T) {
	for _, tc := range []struct{ id, game, remote string }{
		{"MP4V00001", "GMPE01", "data/mp4/GMPE01.rvz"},
		{"MP5V00001", "GP5E01", "data/mp5/GP5E01.rvz"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			dir := t.TempDir()
			vpk := filepath.Join(dir, "port.vpk")
			if err := fakevita.MakeVPK(vpk, tc.id, "Port", nil); err != nil {
				t.Fatal(err)
			}
			r := load(t, vpk)
			image := filepath.Join(dir, "renamed.rvz")
			b := make([]byte, 0x300)
			copy(b, "RVZ\x01")
			be := binary.BigEndian
			be.PutUint32(b[12:], 0xdc)
			be.PutUint64(b[0x24:], 0x1000)
			be.PutUint64(b[0x2c:], uint64(len(b)))
			be.PutUint32(b[0x48:], 1)
			be.PutUint32(b[0x54:], 1<<17)
			copy(b[0x58:], tc.game)
			be.PutUint32(b[0x58+0x1c:], 0xc2339f3d)
			if err := os.WriteFile(image, b, 0600); err != nil {
				t.Fatal(err)
			}
			CheckInput(r.Inputs[0], image)
			r.Inputs[1].State = "skip"
			drive := t.TempDir()
			for _, sub := range []string{"app/" + tc.id, "VitaShell", filepath.Dir(tc.remote) + "/save"} {
				if err := os.MkdirAll(filepath.Join(drive, sub), 0755); err != nil {
					t.Fatal(err)
				}
			}
			save := filepath.Join(drive, filepath.Dir(tc.remote), "save", "player.gci")
			if err := os.WriteFile(save, []byte("mine"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Run(context.Background(), r, Options{Drive: drive, Cache: t.TempDir()}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(drive, tc.remote))
			if err != nil || string(data) != string(b) {
				t.Fatalf("wrong disc copy: %v", err)
			}
			if s, err := os.ReadFile(save); err != nil || string(s) != "mine" {
				t.Error("changed player save")
			}
			if err := os.WriteFile(filepath.Join(drive, "app", tc.id, "eboot.bin"), []byte("installed"), 0600); err != nil {
				t.Fatal(err)
			}
			p, err := Check(context.Background(), nil, drive, r)
			if err != nil || !p.Inputs["game"] {
				t.Fatalf("did not reuse image: %+v %v", p, err)
			}
			if err := os.Remove(filepath.Join(drive, "app", tc.id, "eboot.bin")); err != nil {
				t.Fatal(err)
			}
			if p, err = Check(context.Background(), nil, drive, r); err != nil || p.Installed || !p.Inputs["game"] {
				t.Fatal("deleting the app lost the game data record")
			}
			if err := os.Truncate(filepath.Join(drive, tc.remote), 40); err != nil {
				t.Fatal(err)
			}
			if p, err = Check(context.Background(), nil, drive, r); err != nil || p.Inputs["game"] {
				t.Fatal("accepted short image")
			}
			if _, err := Run(context.Background(), r, Options{Drive: drive, Cache: t.TempDir()}); err == nil {
				t.Fatal("overwrote unrecognised disc")
			}
			if st, err := os.Stat(filepath.Join(drive, tc.remote)); err != nil || st.Size() != 40 {
				t.Fatal("changed existing image")
			}
		})
	}
}

func TestPartyTreeMissingFile(t *testing.T) {
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, "data/mp5/game/files"), 0700); err != nil {
		t.Fatal(err)
	}
	fs := driveFiles{&driveTarget{root: d}}
	entries := map[string]int64{"files/a": 3, "files/b": 3}
	for i, n := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(d, "data/mp5/game/files", n), []byte("123"), 0600); err != nil {
			t.Fatal(err)
		}
		if partyTreeComplete(fs, "ux0:data/mp5/game", entries) != (i == 1) {
			t.Fatalf("unexpected tree state at %d", i)
		}
	}
}

func TestNHLPreparedGameIsNotReplaced(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "original")
	b := make([]byte, 0x3b9)
	copy(b, "LIVE")
	binary.BigEndian.PutUint32(b[0x340:], 0xad0e)
	binary.BigEndian.PutUint32(b[0x344:], 0xd0000)
	binary.BigEndian.PutUint32(b[0x360:], 0x58410975)
	binary.LittleEndian.PutUint16(b[0x37c:], 1)
	if err := os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(p, 200<<20); err != nil {
		t.Fatal(err)
	}
	in := &release.Input{Need: release.Need{Type: release.NeedNHL, GameID: "58410975", To: "ux0:data/nhl3on3/game"}}
	CheckInput(in, p)
	drive := &driveTarget{root: d}
	files, err := preparePort(in, drive)
	if err != nil || len(files) != 1 || files[0].remote != "ux0:data/nhl3on3/game/58410975" {
		t.Fatalf("%+v %v", files, err)
	}
	path := filepath.Join(d, "data", "nhl3on3", "game")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "default.xex"), []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := preparePort(in, drive); err == nil {
		t.Fatal("allowed shadowed package")
	}
}
