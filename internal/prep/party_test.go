package prep

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func partyTestImage() []byte {
	b := make([]byte, 0x1000)
	copy(b, "GMPE01")
	b[7] = 1
	put := binary.BigEndian.PutUint32
	put(b[0x1c:], 0xc2339f3d)
	put(b[0x424:], 0x800)
	put(b[0x428:], 48)
	f := b[0x800:]
	f[0] = 1
	put(f[8:], 3)
	f[12] = 1
	put(f[20:], 3)
	put(f[24:], 4)
	put(f[28:], 0xf00)
	put(f[32:], 4)
	copy(f[36:], "dir\x00one\x00")
	return b
}

func TestPartyImages(t *testing.T) {
	iso := partyTestImage()
	path := filepath.Join(t.TempDir(), "renamed")
	check := func(b []byte, ext string) {
		t.Helper()
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		d, suffix, err := PartyDisc(path, "GMPE01")
		if ext == "" {
			if err == nil {
				t.Fatal("invalid image accepted")
			}
			return
		}
		if err != nil || suffix != ext || d.GameID != "GMPE01" || d.Revision != 1 || d.Folder {
			t.Fatalf("%s: %+v %q %v", ext, d, suffix, err)
		}
		if _, _, err := PartyDisc(path, "GP5E01"); err == nil {
			t.Fatal("wrong game accepted")
		}
	}
	check(iso, ".iso")
	check(iso[:0xf03], "")
	check(iso[:0x200], "")
	c := make([]byte, 0x8000)
	copy(c, "CISO")
	binary.LittleEndian.PutUint32(c[4:], 0x8000)
	c[8] = 1
	check(append(c, iso...), ".ciso")
	c[9] = 1
	check(append(c, iso...), "")
	for _, typ := range []string{"RVZ", "WIA"} {
		b := make([]byte, 0x200)
		copy(b, typ+"\x01")
		be := binary.BigEndian
		be.PutUint32(b[12:], 0xdc)
		be.PutUint64(b[0x24:], uint64(len(iso)))
		be.PutUint64(b[0x2c:], uint64(len(b)))
		be.PutUint32(b[0x48:], 1)
		be.PutUint32(b[0x54:], 1<<17)
		copy(b[0x58:], iso[:128])
		check(b, "."+strings.ToLower(typ))
		check(b[:len(b)-1], "")
		be.PutUint32(b[0x4c:], 1)
		check(b, "")
	}
	for _, raw := range []bool{true, false} {
		b := make([]byte, 44)
		le := binary.LittleEndian
		le.PutUint32(b, 0xb10bc001)
		le.PutUint64(b[16:], uint64(len(iso)))
		le.PutUint32(b[24:], uint32(len(iso)))
		le.PutUint32(b[28:], 1)
		if raw {
			le.PutUint64(b[32:], 1<<63)
			b = append(b, iso...)
		} else {
			var packed bytes.Buffer
			z := zlib.NewWriter(&packed)
			z.Write(iso)
			z.Close()
			b = append(b, packed.Bytes()...)
		}
		le.PutUint64(b[8:], uint64(len(b)-44))
		check(b, ".gcz")
		check(b[:len(b)-1], "")
		le.PutUint32(b[24:], 0xffffffff)
		check(b, "")
	}
}

func TestPartyExtraction(t *testing.T) {
	root := t.TempDir()
	write := func(name string, b []byte) {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	iso := partyTestImage()
	write("sys/boot.bin", iso[:partyBootSize])
	write("sys/fst.bin", iso[0x800:0x830])
	write("sys/main.dol", []byte("test"))
	write("files/dir/one", []byte("game"))
	write("files/save.gci", []byte("keep"))
	write("sys/unrelated", []byte("keep"))
	d, suffix, paths, err := PartySource(root, "GMPE01")
	if err != nil || !d.Folder || suffix != "" || d.Root != root {
		t.Fatalf("%+v %q %v", d, suffix, err)
	}
	if strings.Join(paths, " ") != "sys/boot.bin sys/main.dol sys/fst.bin files/dir/one" {
		t.Fatal(paths, err)
	}
	if _, _, err := PartyDisc(root, "GP5E01"); err == nil {
		t.Fatal("wrong extracted disc accepted")
	}
	write("files/dir/one", []byte("cut"))
	if _, _, err := PartyDisc(root, "GMPE01"); err == nil {
		t.Fatal("short file accepted")
	}
	write("files/dir/one", []byte("game"))
	copy(iso[0x824:], "..\x00")
	write("sys/fst.bin", iso[0x800:0x830])
	if _, err := PartyFiles(root); err == nil {
		t.Fatal("invalid table entry accepted")
	}
}

func TestPartyInventory(t *testing.T) {
	table := partyTestImage()[0x800:0x830]
	m, err := PartyInventory(table)
	if err != nil || len(m) != 1 || m["files/dir/one"] != 4 {
		t.Fatalf("unexpected inventory: %v %v", m, err)
	}
	for _, name := range []string{"../", "a/b", "a:b", "a\nb", ".."} {
		copy(table[40:], name+"\x00")
		if m, err := PartyInventory(table); m != nil || err == nil {
			t.Fatalf("invalid name %q returned %v, %v", name, m, err)
		}
	}
}

func TestPartyLocalDiscs(t *testing.T) {
	for _, id := range []string{"GMPE01", "GP5E01"} {
		t.Run(id, func(t *testing.T) {
			path := os.Getenv("PARTY_TEST_" + id)
			if path == "" {
				t.Skip("set PARTY_TEST_" + id)
			}
			d, suffix, paths, err := PartySource(path, id)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s rev %d image suffix %s, folder: %t", d.GameID, d.Revision, suffix, d.Folder)
			if d.Folder {
				table, err := os.ReadFile(filepath.Join(d.Root, "sys", "fst.bin"))
				if err != nil {
					t.Fatal(err)
				}
				m, err := PartyInventory(table)
				if err != nil || len(paths) < 4 || len(m) < 1 {
					t.Fatalf("files %d, FST entries %d: %v", len(paths), len(m), err)
				}
				t.Logf("verified %d paths (%d FST files)", len(paths), len(m))
			}
		})
	}
}
