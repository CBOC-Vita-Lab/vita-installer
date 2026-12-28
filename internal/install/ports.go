package install

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/prep"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

// A stock Melee ISO is playable as-is. Keep the extracted route for
// compressed media, other recipes, or when an existing tree takes priority.
func directMelee(in *release.Input, size int64) bool {
	if in.Type != release.NeedGCDisc || in.GameID != "GALE01" || in.To != "ux0:data/melee-hd/game" || in.Revision == nil || *in.Revision != 2 || len(in.Prepare) > 0 || len(in.Verify) > 0 {
		return false
	}
	f, err := os.Open(in.Path)
	if err != nil {
		return false
	}
	defer f.Close()
	var h [0x440]byte
	_, err = io.ReadFull(f, h[:])
	return err == nil && stockMeleeISO(h[:], size)
}

// All three ports read their own disc formats. Neither selection nor
// installation needs an unpacker, a build tool or a second local copy.
func portFiles(in *release.Input, source string) ([]item, error) {
	files := map[string]string{}
	var err error
	switch in.Type {
	case release.NeedParty:
		disc, suffix, list, err := prep.PartySource(source, in.GameID)
		if err != nil {
			return nil, err
		}
		if disc.Folder {
			for _, file := range list {
				files["game/"+file] = filepath.Join(disc.Root, filepath.FromSlash(file))
			}
		} else {
			files[in.GameID+suffix] = source
		}
	case release.NeedNHL:
		files, err = prep.NHLFiles(source)
		if err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("unknown game input")
	}
	out := make([]item, 0, len(files))
	for name, p := range files {
		st, err := os.Lstat(p)
		if err != nil || !st.Mode().IsRegular() {
			return nil, fmt.Errorf("cannot read game file %s", name)
		}
		out = append(out, item{local: p, remote: in.To + "/" + name, size: st.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].remote < out[j].remote })
	return out, nil
}

func preparePort(in *release.Input, t target) ([]item, error) {
	files, err := portFiles(in, in.Path)
	if err != nil {
		return nil, err
	}
	if in.Type == release.NeedParty && len(files) == 1 && t.exists(in.To+"/game/sys/boot.bin") {
		return nil, errors.New("an extracted game already takes priority on this Vita. Choose an extracted folder instead or back up and move the existing game folder first")
	}
	if len(files) == 1 {
		files[0].image = true
	}
	if in.Type == release.NeedNHL {
		if len(files) == 1 && t.exists(in.To+"/default.xex") {
			return nil, errors.New("NHL already has an extracted game. Keep it for the update, or back it up and move it before choosing a package")
		}
		if len(files) > 1 && (t.exists(in.To+"/data0.big.orig") || t.exists(in.To+"/data0.bh.orig")) {
			return nil, errors.New("NHL has already prepared this folder. Keep it for the update or back it up and move it before replacing the game")
		}
	}
	return files, nil
}

// A valid extracted tree takes precedence over a disc image. Only trust a
// standalone image when its name and size match a completed transfer.
func portInPlace(fs vitaFiles, in *release.Input, receipt *Receipt) bool {
	if in.Type == release.NeedParty {
		root := in.To + "/game"
		if fs.exists(root + "/sys/boot.bin") {
			boot, err := fs.read(root+"/sys/boot.bin", 0x440)
			if err != nil || len(boot) < 0x440 || string(boot[:6]) != in.GameID || binary.BigEndian.Uint32(boot[0x1c:]) != 0xc2339f3d {
				return false
			}
			for _, name := range []string{"sys/main.dol", "sys/fst.bin"} {
				if size, ok, err := fs.size(root + "/" + name); err != nil || !ok || size <= 0 {
					return false
				}
			}
			table, err := fs.read(root+"/sys/fst.bin", (8<<20)+1)
			if err != nil {
				return false
			}
			entries, err := prep.PartyInventory(table)
			return err == nil && partyTreeComplete(fs, root, entries)
		}
	} else if fs.exists(in.To + "/default.xex") {
		for _, name := range prep.NHLRequired {
			size, ok, err := fs.size(in.To + "/" + name)
			if err != nil || !ok || size <= 0 {
				return false
			}
			if !prep.NHLSizeOK(name, size) {
				if name != "data0.big" && name != "data0.bh" {
					return false
				}
				backup, ok, err := fs.size(in.To + "/" + name + ".orig")
				if err != nil || !ok || !prep.NHLSizeOK(name, backup) {
					return false
				}
			}
		}
		return true
	}
	if receipt == nil || receipt.GameBytes <= 0 || !strings.HasPrefix(receipt.GameFile, in.GameID) || strings.ContainsAny(receipt.GameFile, "/\\:") {
		return false
	}
	size, ok, err := fs.size(in.To + "/" + receipt.GameFile)
	return ok && err == nil && size == receipt.GameBytes
}

// One listing per directory rather than hundreds of FTP round trips.
func partyTreeComplete(fs vitaFiles, root string, entries map[string]int64) bool {
	dirs := make(map[string]map[string]int64)
	for name, need := range entries {
		dir := root + "/" + path.Dir(name)
		if dirs[dir] == nil {
			sizes := make(map[string]int64)
			switch f := fs.(type) {
			case ftpFiles:
				files, err := f.c.List(dir)
				if err != nil {
					return false
				}
				for _, file := range files {
					if !file.IsDir {
						sizes[file.Name] = file.Size
					}
				}
			case driveFiles:
				var err error
				sizes, _, err = f.d.sizes(context.Background(), 0, dir)
				if err != nil {
					return false
				}
			default:
				return false
			}
			dirs[dir] = sizes
		}
		if size, ok := dirs[dir][path.Base(name)]; !ok || size < need {
			return false
		}
	}
	return len(entries) > 0
}
