package prep

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Original XBLA file list from NHL 1.0's vita/prepare/known_good.json.
// Only ship these paths, never backups, converted files, or player settings.
// The game checks the contents on the Vita before preparing them.
var nhlOriginals = []struct {
	name     string
	size     int64
	required bool
}{
	{"ArcadeInfo.xml", 4388, false},
	{"audioboot.bh", 368, true},
	{"audioboot.big", 37111656, true},
	{"banner.png", 70430, false},
	{"boot.bh", 1488, true},
	{"boot.big", 1224138, true},
	{"brickwall.png", 6313, false},
	{"data0.bh", 23920, true},
	{"data0.big", 117544060, true},
	{"db/nhlng.db", 1903376, false},
	{"default.xex", 6324224, true},
	{"doubleup.png", 9671, false},
	{"fe/loc/nhl_eng_us.db", 517988, false},
	{"fe/movies/bootflow_1_eng.vp6", 3152024, false},
	{"gamedata/aidata.bh", 256, true},
	{"gamedata/aidata.big", 20323, true},
	{"gamedata/anim/anim.cba", 20138224, false},
	{"gamedata/nis.bh", 80, true},
	{"gamedata/nis.big", 34816, true},
	{"iceman.png", 10592, false},
	{"juggernaut.png", 7635, false},
	{"laserbeam.png", 11128, false},
	{"letsplay.png", 11870, false},
	{"options.viv", 284, false},
	{"overandout.png", 8858, false},
	{"racetovictory.png", 10557, false},
	{"rating_cero.png", 7633, false},
	{"rating_esrb.png", 4514, false},
	{"rating_oflc_aus.png", 1122, false},
	{"rating_pegi.png", 13885, false},
	{"rating_usk.png", 1864, false},
	{"scorebig.png", 8722, false},
	{"superspeed.png", 7423, false},
	{"teamplayer.png", 7272, false},
	{"title64.png", 7640, false},
	{"trickster.png", 7366, false},
}

// NHLRequired lists the original files needed for a playable extraction.
var NHLRequired = func() []string {
	var names []string
	for _, f := range nhlOriginals {
		if f.required {
			names = append(names, f.name)
		}
	}
	return names
}()

const nhlHeaderSize = 0x3b9

func NHLSizeOK(name string, size int64) bool {
	for _, f := range nhlOriginals {
		if f.name == name {
			return f.size == size
		}
	}
	return false
}

// NHLHeader checks the base Arcade title and STFS metadata, not the payload.
// The header fields follow the release's nhl3on3_stfs.cpp Package::Open.
func NHLHeader(b []byte) bool {
	if len(b) < nhlHeaderSize {
		return false
	}
	switch string(b[:4]) {
	case "LIVE", "PIRS", "CON ":
	default:
		return false
	}
	u32 := binary.BigEndian.Uint32
	headerSize := u32(b[0x340:])
	tables := binary.LittleEndian.Uint16(b[0x37c:])
	return u32(b[0x344:]) == 0x000d0000 && u32(b[0x360:]) == 0x58410975 &&
		u32(b[0x3a9:]) == 0 && headerSize >= nhlHeaderSize && headerSize <= 1<<20 &&
		tables >= 1 && tables <= 4
}

// NHLFiles maps paths relative to the Vita game directory to source files.
// The Vita accepts a single package (no special extension) or its contents
// directly inside game/. No extraction or conversion takes place here.
func NHLFiles(path string) (map[string]string, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if st.Mode().IsRegular() {
		f, err := os.Open(root)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		var h [nhlHeaderSize]byte
		if _, err := io.ReadFull(f, h[:]); err != nil || !NHLHeader(h[:]) {
			return nil, errors.New("choose the original 3 on 3 NHL Arcade package (Xbox 360, 58410975), not an update or add-on")
		}
		minSize := int64(binary.BigEndian.Uint32(h[0x340:]))
		for _, file := range nhlOriginals {
			if file.required {
				minSize += file.size
			}
		}
		if st.Size() < minSize {
			return nil, errors.New("this 3 on 3 NHL Arcade package is incomplete")
		}
		return map[string]string{"58410975": root}, nil
	}
	if !st.IsDir() {
		return nil, errors.New("choose a regular NHL package or extracted folder, not a link")
	}

	files := make(map[string]string)
	for _, file := range nhlOriginals {
		// Lstat every component, including subfolders like gamedata/.
		p := root
		for _, part := range strings.Split(file.name, "/") {
			p = filepath.Join(p, part)
			st, err = os.Lstat(p)
			if err != nil {
				break
			}
			if st.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("the NHL folder contains a link at %s", file.name)
			}
		}
		if os.IsNotExist(err) {
			if file.required {
				return nil, fmt.Errorf("missing %s: choose the complete NHL folder containing default.xex", file.name)
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		if !st.Mode().IsRegular() || st.Size() != file.size {
			return nil, fmt.Errorf("%s does not match the original NHL release; choose an unmodified extraction", file.name)
		}
		files[file.name] = p
	}
	return files, nil
}
