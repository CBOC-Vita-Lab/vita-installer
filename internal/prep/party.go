package prep

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const partyBootSize = 0x440
const partyTableLimit = 8 << 20

var errPartyDisc = errors.New("this GameCube disc is damaged or incomplete; choose a complete ISO, RVZ or extracted folder")

// PartyDisc identifies a directly playable image by content, not by the
// name it was given on the PC. Folders need the complete disc file tree.
func PartyDisc(path, gameID string) (*Disc, string, error) {
	d, suffix, _, err := PartySource(path, gameID)
	return d, suffix, err
}

// PartySource additionally returns the validated paths of a folder so
// staging does not need to walk the extraction a second time.
func PartySource(path, gameID string) (*Disc, string, []string, error) {
	d, suffix, err := partyHeader(path, gameID)
	if err != nil || !d.Folder {
		return d, suffix, nil, err
	}
	files, err := PartyFiles(d.Root)
	if err != nil {
		return nil, "", nil, err
	}
	return d, suffix, files, nil
}

func partyHeader(path, gameID string) (*Disc, string, error) {
	if gameID != "GMPE01" && gameID != "GP5E01" {
		return nil, "", errors.New("unknown Mario Party disc")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, "", err
	}
	root := ""
	file := path
	if st.IsDir() {
		root, err = FindExtractedRoot(path)
		if err != nil {
			return nil, "", err
		}
		file = filepath.Join(root, "sys", "boot.bin")
		if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
			return nil, "", errors.New("sys/boot.bin must be a regular file")
		}
	} else if !st.Mode().IsRegular() {
		return nil, "", errPartyDisc
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	var header [partyBootSize]byte
	n, err := f.ReadAt(header[:], 0)
	if err != nil && err != io.EOF || n < 48 {
		return nil, "", errPartyDisc
	}
	h := header[:]
	suffix := ".iso"
	be, le := binary.BigEndian, binary.LittleEndian
	switch {
	case root != "":
		if n != len(header) {
			return nil, "", errPartyDisc
		}
		suffix = ""
	case string(h[:4]) == "RVZ\x01" || string(h[:4]) == "WIA\x01":
		// The second header embeds a copy of the first 128 disc bytes.
		suffix = "." + strings.ToLower(string(h[:3]))
		method, chunk := be.Uint32(h[0x4c:]), be.Uint32(h[0x54:])
		if method == 1 || method > 5 || (suffix == ".wia" && method == 5) || chunk > 2<<20 || chunk < 0x8000 || chunk&(chunk-1) != 0 {
			return nil, "", errors.New("unsupported disc compression or block size; use Dolphin to save as ISO or standard RVZ")
		}
		if n < 0x124 || be.Uint32(h[8:]) > 0x01000000 || be.Uint32(h[0x48:]) != 1 || be.Uint64(h[0x2c:]) > uint64(st.Size()) || be.Uint64(h[0x24:]) < partyBootSize {
			return nil, "", errPartyDisc
		}
		h = h[0x58:]
	case string(h[:4]) == "CISO":
		suffix = ".ciso"
		block := le.Uint32(h[4:])
		var index [0x8000 - 8]byte
		if block < 0x8000 || block > 8<<20 || block&(block-1) != 0 || h[8] == 0 {
			return nil, "", errPartyDisc
		}
		if _, err := f.ReadAt(index[:], 8); err != nil {
			return nil, "", errPartyDisc
		}
		var present int64
		for _, b := range index {
			if b != 0 {
				present++
			}
		}
		if st.Size() <= 0x8000+(present-1)*int64(block) {
			return nil, "", errPartyDisc
		}
		if _, err := f.ReadAt(h, 0x8000); err != nil {
			return nil, "", errPartyDisc
		}
	case le.Uint32(h) == 0xb10bc001:
		suffix = ".gcz"
		h, err = partyGCZHeader(f, h, uint64(st.Size()))
		if err != nil {
			return nil, "", err
		}
	case n != len(header):
		return nil, "", errPartyDisc
	}
	if be.Uint32(h[0x1c:]) != 0xc2339f3d {
		return nil, "", errors.New("choose a GameCube disc, not a Wii disc or another file")
	}
	d, err := disc(path, h)
	if err != nil {
		return nil, "", err
	}
	if err = CheckDisc(d, gameID, nil); err != nil {
		return nil, "", err
	}
	d.Root, d.Folder = root, root != ""
	if suffix == ".iso" {
		off, size := int64(be.Uint32(h[0x424:])), int64(be.Uint32(h[0x428:]))
		if off < partyBootSize || size > partyTableLimit || off+size > st.Size() {
			return nil, "", errPartyDisc
		}
		fst := make([]byte, size)
		if _, err = f.ReadAt(fst, off); err != nil {
			return nil, "", errPartyDisc
		}
		if err = checkPartyTable(fst, st.Size(), nil); err != nil {
			return nil, "", err
		}
	}
	return d, suffix, nil
}

// GCZ puts block offsets and checksums before the payload. Only read the
// first block, with upper bounds on both input and decompressed bytes.
func partyGCZHeader(f io.ReaderAt, h []byte, size uint64) ([]byte, error) {
	le := binary.LittleEndian
	compressed, plain := le.Uint64(h[8:]), le.Uint64(h[16:])
	block, count := uint64(le.Uint32(h[24:])), uint64(le.Uint32(h[28:]))
	base := 32 + 12*count
	if block < 512 || block > 2<<20 || plain < partyBootSize || plain > 4<<30 || count > 1<<22 || count != (plain+block-1)/block || compressed >= 1<<31 || base+compressed > size {
		return nil, errPartyDisc
	}
	const stored = uint64(1) << 63
	first := le.Uint64(h[32:])
	end := compressed
	if count > 1 {
		end = le.Uint64(h[40:]) &^ stored
	}
	if first&^stored != 0 || end == 0 || end > compressed || end > block*2+64 {
		return nil, errPartyDisc
	}
	src := io.NewSectionReader(f, int64(base), int64(end))
	var reader io.Reader = src
	if first&stored == 0 {
		z, err := zlib.NewReader(src)
		if err != nil {
			return nil, errPartyDisc
		}
		defer z.Close()
		reader = z
	}
	data, err := io.ReadAll(io.LimitReader(reader, int64(block+1)))
	if err != nil || uint64(len(data)) > block || uint64(len(data)) < block && uint64(len(data)) < plain {
		return nil, errPartyDisc
	}
	return data, nil
}

// PartyFiles returns only regular files belonging to the extraction. The
// paths are relative to Disc.Root, with forward slashes on all platforms.
func PartyFiles(root string) ([]string, error) {
	if root == "" {
		return nil, errPartyDisc
	}
	var files []string
	for _, p := range []string{"sys", "files", "sys/boot.bin", "sys/main.dol", "sys/fst.bin", "sys/apploader.img", "sys/bi2.bin"} {
		info, err := os.Lstat(filepath.Join(root, p))
		if os.IsNotExist(err) && (p == "sys/apploader.img" || p == "sys/bi2.bin") {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("incomplete game folder: check %s", p)
		}
		if p == "sys" || p == "files" {
			if !info.IsDir() {
				return nil, fmt.Errorf("expected %s to be a folder", p)
			}
			continue
		}
		if !info.Mode().IsRegular() || info.Size() == 0 || p == "sys/boot.bin" && info.Size() < partyBootSize {
			return nil, fmt.Errorf("invalid game folder: check %s", p)
		}
		files = append(files, p)
	}
	table, err := os.Open(filepath.Join(root, "sys", "fst.bin"))
	if err != nil {
		return nil, err
	}
	defer table.Close()
	fst, err := io.ReadAll(io.LimitReader(table, partyTableLimit+1))
	if err != nil {
		return nil, err
	}
	err = checkPartyTable(fst, 0, func(rel string, dir bool, size int64) error {
		st, err := os.Lstat(filepath.Join(root, rel))
		if err != nil || dir && !st.IsDir() || !dir && (!st.Mode().IsRegular() || st.Size() < size) {
			return fmt.Errorf("incomplete game folder: check %s", rel)
		}
		if !dir {
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// PartyInventory lists minimum lengths for files/ only. The sys/ files
// themselves aren't listed in the GameCube FST.
func PartyInventory(table []byte) (map[string]int64, error) {
	files := make(map[string]int64)
	err := checkPartyTable(table, 0, func(rel string, dir bool, size int64) error {
		if !dir {
			files[rel] = size
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// A GameCube FST is a preorder traversal. Directory records give the
// index past their subtree, and names live after the fixed-size records.
func checkPartyTable(b []byte, discSize int64, visit func(string, bool, int64) error) error {
	if len(b) < 25 || len(b) > partyTableLimit || b[0] != 1 {
		return errPartyDisc
	}
	be := binary.BigEndian
	count := int(be.Uint32(b[8:]))
	if count < 2 || count > 65536 || count > (len(b)-1)/12 {
		return errPartyDisc
	}
	names := b[count*12:]
	type dir struct {
		index, end int
		path       string
	}
	stack := []dir{{0, count, ""}}
	seen := make(map[string]bool)
	files := 0
	for i := 1; i < count; i++ {
		for stack[len(stack)-1].end == i {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1]
		rec := b[i*12:]
		offset := int(be.Uint32(rec) & 0xffffff)
		if offset >= len(names) {
			return errPartyDisc
		}
		pool := names[offset:]
		if len(pool) > 128 {
			pool = pool[:128]
		}
		n := bytes.IndexByte(pool, 0)
		if n < 1 {
			return errPartyDisc
		}
		name := string(pool[:n])
		if strings.ContainsAny(name, "/\\:\r\n") || name == "." || !filepath.IsLocal(name) {
			return errPartyDisc
		}
		rel := filepath.Join(parent.path, name)
		key := strings.ToLower(rel)
		if len(rel) > 255 || seen[key] {
			return errPartyDisc
		}
		seen[key] = true
		start, length := be.Uint32(rec[4:]), be.Uint32(rec[8:])
		switch rec[0] {
		case 1:
			if start != uint32(parent.index) || length <= uint32(i) || length > uint32(parent.end) || len(stack) > 16 {
				return errPartyDisc
			}
			stack = append(stack, dir{i, int(length), rel})
		case 0:
			files++
			if discSize > 0 && int64(start)+int64(length) > discSize {
				return errPartyDisc
			}
		default:
			return errPartyDisc
		}
		if visit != nil {
			if err := visit("files/"+filepath.ToSlash(rel), rec[0] == 1, int64(length)); err != nil {
				return err
			}
		}
	}
	if files == 0 {
		return errPartyDisc
	}
	return nil
}
