package install

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/device"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/fakevita"
)

func TestImplicitDataNeverReplacesSaves(t *testing.T) {
	for _, drive := range []bool{false, true} {
		rel, dir := makeRelease(t, false)
		r := load(t, rel)
		if !r.PreserveBundled || len(r.Copies) != 3 {
			t.Fatalf("expected data bundle: %+v", r.Copies)
		}
		v, err := fakevita.Start(filepath.Join(dir, "vita"), true, false)
		if err != nil {
			t.Fatal(err)
		}
		opt := Options{Vita: &device.Vita{Host: "127.0.0.1", Port: v.Port()}, Cache: t.TempDir()}
		if drive {
			opt.Vita = nil
			opt.Drive = filepath.Join(v.Root, "ux0")
			os.MkdirAll(filepath.Join(opt.Drive, "VitaShell"), 0755)
		}
		save := filepath.Join(v.Root, "ux0", "data", "mygame", "save", "Slot1.SAV")
		if err := os.MkdirAll(filepath.Dir(save), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(save, []byte("my save"), 0600); err != nil {
			t.Fatal(err)
		}
		_, err = Run(context.Background(), r, opt)
		v.Close()
		if err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(save); err != nil || string(data) != "my save" {
			t.Fatalf("existing save changed, %v", err)
		}
		entries, _ := os.ReadDir(filepath.Dir(save))
		if len(entries) != 1 {
			t.Fatal("duplicate case variant of save file")
		}
		mustFile(t, v.Root, "ux0/data/mygame/big.bin")
	}
}
