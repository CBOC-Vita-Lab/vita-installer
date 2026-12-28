package install

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

// Emulate stock image sizes without allocating a disc in the test suite.
type installedDiscFiles struct {
	headers   map[string][]byte
	sizeBytes int64
}

func (f installedDiscFiles) exists(p string) bool {
	_, ok := f.headers[p]
	return ok
}
func (f installedDiscFiles) size(p string) (int64, bool, error) {
	return f.sizeBytes, f.exists(p), nil
}
func (f installedDiscFiles) read(p string, limit int64) ([]byte, error) {
	if !f.exists(p) {
		return nil, os.ErrNotExist
	}
	if limit > 0x440 {
		panic("expected only an image header to be fetched")
	}
	return f.headers[p], nil
}

func TestMeleeManualDisc(t *testing.T) {
	rev := 2
	input := &release.Input{Need: release.Need{Type: release.NeedGCDisc, GameID: "GALE01", Revision: &rev, To: "ux0:data/melee-hd/game"}}
	header := func() []byte {
		b := make([]byte, 0x440)
		copy(b, "GALE01\x00\x02")
		binary.BigEndian.PutUint32(b[0x1c:], 0xc2339f3d)
		binary.BigEndian.PutUint32(b[0x424:], 0x40000)
		binary.BigEndian.PutUint32(b[0x428:], 0x1000)
		return b
	}
	const (
		hd     = "ux0:data/melee-hd/GALE01.iso"
		legacy = "ux0:data/melee/GALE01.iso"
		stock  = 1459978240
	)
	badRev, badGame, badMagic, badTable := header(), header(), header(), header()
	badRev[7] = 1
	badGame[3] = 'J'
	badMagic[0x1c] = 0
	binary.BigEndian.PutUint32(badTable[0x424:], 0xffffffff)
	for _, tc := range []struct {
		name        string
		files       map[string][]byte
		size        int64
		drive, want bool
	}{
		{"current drive", map[string][]byte{hd: header()}, stock, true, true},
		{"legacy drive", map[string][]byte{legacy: header()}, stock, true, true},
		{"PS TV", map[string][]byte{"uma0:data/melee-hd/GALE01.iso": header()}, stock, false, true},
		{"unmounted USB", map[string][]byte{"uma0:data/melee-hd/GALE01.iso": header()}, stock, true, false},
		{"current first", map[string][]byte{hd: badRev, legacy: header()}, stock, false, false},
		{"broken extraction", map[string][]byte{hd: header(), input.To: nil}, stock, true, false},
		{"wrong game", map[string][]byte{hd: badGame}, stock, true, false},
		{"wrong format", map[string][]byte{hd: badMagic}, stock, true, false},
		{"short read", map[string][]byte{hd: header()[:32]}, stock, true, false},
		{"incomplete", map[string][]byte{hd: header()}, stock - 1, true, false},
		{"invalid table", map[string][]byte{hd: badTable}, stock, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := installedDiscFiles{tc.files, tc.size}
			if got := inPlace(fs, input, tc.drive); got != tc.want {
				t.Fatalf("skip=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestInfectedDiscChecksWithoutDesktopKit(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		dir := t.TempDir()
		app := filepath.Join(dir, "infected.vpk")
		if err := fakevita.MakeVPK(app, "INFC00001", "Infected", nil); err != nil {
			t.Fatal(err)
		}
		if legacy {
			b := []byte(`{"titleId":"INFC00001","package":{"path":"infected.vpk"},"requiredInputs":[{"kind":"infected-disc","id":"disc"}],"destinations":{"data":"ux0:data/infected"}}`)
			if err := os.WriteFile(filepath.Join(dir, "cboc-release.json"), b, 0600); err != nil {
				t.Fatal(err)
			}
		}
		r := load(t, app)
		in := r.Unmet()
		if in == nil || in.Type != release.NeedPSPISO || in.Check == nil || in.Check.File != bootFile || in.Check.SHA256 != "952d4bb2c08209f4cbc0020d95c4cc601e9944cad5c7ade4c1d060fe8daab1bc" {
			t.Fatalf("legacy=%t: missing Infected disc check", legacy)
		}
		CheckInput(in, writeTemp(t, "wrong.iso", isoWithBoot([]byte("other US revision"), "")))
		if in.State != "error" || !strings.Contains(in.Message, "1.02") {
			t.Fatalf("legacy=%t: expected a disc version error, got %+v", legacy, in)
		}
	}
}
