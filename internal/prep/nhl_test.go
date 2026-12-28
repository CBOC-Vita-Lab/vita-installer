package prep

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func nhlTestHeader() []byte {
	h := make([]byte, 0x3b9)
	copy(h, "LIVE")
	binary.BigEndian.PutUint32(h[0x340:], 0xad0e)
	binary.BigEndian.PutUint32(h[0x344:], 0x000d0000)
	binary.BigEndian.PutUint32(h[0x360:], 0x58410975)
	binary.LittleEndian.PutUint16(h[0x37c:], 1)
	return h
}

func TestNHLHeader(t *testing.T) {
	h := nhlTestHeader()
	for _, magic := range []string{"CON ", "PIRS", "LIVE"} {
		copy(h, magic)
		if !NHLHeader(h) {
			t.Errorf("refused %s", magic)
		}
	}
	for _, i := range []int{0, 0x340, 0x344, 0x363, 0x3a9, 0x37c} {
		bad := nhlTestHeader()
		bad[i] ^= 1
		if NHLHeader(bad) {
			t.Errorf("accepted bad field at %x", i)
		}
	}
	if NHLHeader(nil) || NHLHeader(h[:len(h)-1]) {
		t.Error("accepted truncated header")
	}
}

func TestNHLPackage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "extensionless")
	if err := os.WriteFile(p, nhlTestHeader(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NHLFiles(p); err == nil {
		t.Fatal("accepted a header without a package")
	}
	if err := os.Truncate(p, 200<<20); err != nil {
		t.Fatal(err)
	}
	got, err := NHLFiles(p)
	if err != nil || len(got) != 1 || got["58410975"] != p {
		t.Fatalf("unexpected package mapping %v, %v", got, err)
	}
}

func TestNHLExtracted(t *testing.T) {
	d := t.TempDir()
	for _, name := range []string{"save.dat", "data0.big.orig", "settings.txt", "58410975"} {
		if err := os.WriteFile(filepath.Join(d, name), []byte("ignore"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range nhlOriginals {
		if !file.required && file.name != "db/nhlng.db" {
			continue
		}
		p := filepath.Join(d, filepath.FromSlash(file.name))
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(p, file.size); err != nil {
			t.Fatal(err)
		}
	}
	got, err := NHLFiles(d)
	if err != nil || len(NHLRequired) != 11 || len(got) != 12 || got["db/nhlng.db"] != filepath.Join(d, "db", "nhlng.db") {
		t.Fatalf("unexpected extracted files %v, %v", got, err)
	}
	for _, name := range NHLRequired {
		if got[name] != filepath.Join(d, filepath.FromSlash(name)) {
			t.Errorf("missing %s", name)
		}
	}
	t.Run("symlinks", func(t *testing.T) {
		dir := filepath.Join(d, "db")
		link := filepath.Join(d, "fe")
		if err := os.Symlink(dir, link); err != nil {
			t.Skip("symlinks unavailable")
		}
		defer os.Remove(link)
		if _, err := NHLFiles(d); err == nil {
			t.Fatal("followed linked subfolder")
		}
		if _, err := NHLFiles(link); err == nil {
			t.Fatal("accepted linked root")
		}
	})
	if err := os.Truncate(filepath.Join(d, "data0.big"), 123); err != nil {
		t.Fatal(err)
	}
	if _, err := NHLFiles(d); err == nil {
		t.Fatal("accepted an incomplete extraction")
	}
	if err := os.Remove(filepath.Join(d, "default.xex")); err != nil {
		t.Fatal(err)
	}
	if _, err := NHLFiles(d); err == nil {
		t.Fatal("accepted a folder without default.xex")
	}
}
