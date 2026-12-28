package install

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/device"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/ftp"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

// Present is what is already on the Vita for a release.
type Present struct {
	Installed bool            // the app is installed
	Inputs    map[string]bool // inputs whose files are already in place (by input ID)
	Receipt   *Receipt        // what this installer last installed for this app, if anything
	Same      bool            // and it was exactly this release
}

// vitaFiles reads a few things from the Vita, over FTP or from a drive.
type vitaFiles interface {
	exists(path string) bool
	size(path string) (int64, bool, error)
	read(path string, limit int64) ([]byte, error)
}

type ftpFiles struct{ c *ftp.Conn }

func (f ftpFiles) exists(p string) bool               { ok, _ := f.c.Exists(p); return ok }
func (f ftpFiles) size(p string) (int64, bool, error) { return f.c.Size(p) }
func (f ftpFiles) read(p string, limit int64) ([]byte, error) {
	return f.c.Retrieve(p, limit)
}

type driveFiles struct{ d *driveTarget }

func (f driveFiles) exists(p string) bool { return f.d.exists(p) }
func (f driveFiles) size(p string) (int64, bool, error) {
	lp, err := f.d.local(p)
	if err != nil {
		return 0, false, err
	}
	st, err := os.Stat(lp)
	if os.IsNotExist(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if !st.Mode().IsRegular() {
		return 0, false, nil
	}
	return st.Size(), true, nil
}
func (f driveFiles) read(p string, limit int64) ([]byte, error) {
	lp, err := f.d.local(p)
	if err != nil {
		return nil, err
	}
	fh, err := os.Open(lp)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	return io.ReadAll(io.LimitReader(fh, limit))
}

// Check looks at the Vita (or a mounted drive) to see whether the app is
// installed and which of the player's files are already there, so a
// reinstall or update does not ask for the game again.
func Check(ctx context.Context, v *device.Vita, drive string, r *release.Release) (*Present, error) {
	var fs vitaFiles
	if v != nil {
		c, err := ftp.Dial(ctx, v.Addr(), 8*time.Second)
		if err != nil {
			return nil, err
		}
		defer c.Close()
		fs = ftpFiles{c}
	} else if drive != "" {
		fs = driveFiles{&driveTarget{root: drive}}
	} else {
		return &Present{Inputs: map[string]bool{}}, nil
	}
	p := &Present{Inputs: map[string]bool{}}
	p.Installed = fs.exists("ux0:app/" + r.TitleID + "/eboot.bin")
	var record *Receipt
	if b, err := fs.read(receiptPath(r.TitleID), 4<<20); err == nil {
		if saved := parseReceipt(b); saved != nil && saved.TitleID == r.TitleID {
			record = saved
			if p.Installed {
				p.Receipt = saved
				p.Same = saved.Build == buildHash(r)
			}
		}
	}
	for _, in := range r.Inputs {
		if in.Type == release.NeedParty || in.Type == release.NeedNHL {
			p.Inputs[in.ID] = portInPlace(fs, in, record)
			continue
		}
		p.Inputs[in.ID] = inPlace(fs, in, drive != "")
	}
	return p, nil
}

func inPlace(fs vitaFiles, in *release.Input, drive bool) bool {
	to := strings.TrimSuffix(in.To, "/")
	switch in.Type {
	case release.NeedShader:
		if drive {
			return false // ur0: is not visible on a drive
		}
		ok, _ := shaderOnVita(fs)
		return ok
	case release.NeedPSPISO, release.NeedFile:
		return fs.exists(to)
	case release.NeedWiiDisc, release.NeedGCDisc, release.NeedFolder:
		if len(in.Prepare) > 0 {
			b, err := fs.read(to+"/"+markerName, 256)
			if err != nil || string(b) != PreparedTag(in) {
				return false
			}
			// A leftover marker alone doesn't make a playable Galaxy install.
			if in.GameID == "RMGE01" {
				return fs.exists(to+"/sys/fst.bin") && fs.exists(to+"/files")
			}
			return true
		}
		if in.Type == release.NeedFolder {
			return false
		}
		// Melee also accepts a manually copied ISO. An extracted tree
		// takes priority, so don't hide a broken one behind an ISO.
		if in.Type == release.NeedGCDisc && in.GameID == "GALE01" && to == "ux0:data/melee-hd/game" &&
			in.Revision != nil && *in.Revision == 2 && len(in.Verify) == 0 && !fs.exists(to) {
			return meleeISOInPlace(fs, drive)
		}
		boot, err := fs.read(to+"/sys/boot.bin", 64)
		if err != nil || len(boot) < 6 || !fs.exists(to+"/files") {
			return false
		}
		if in.GameID != "" && !strings.EqualFold(string(boot[:6]), in.GameID) {
			return false
		}
		if in.Type == release.NeedGCDisc && in.Revision != nil && (len(boot) < 8 || int(boot[7]) != *in.Revision) {
			return false
		}
		for rel, want := range in.Verify {
			data, err := fs.read(to+"/"+rel, 256<<20)
			if err != nil {
				return false
			}
			sum := sha256.Sum256(data)
			if !strings.EqualFold(hex.EncodeToString(sum[:]), want) {
				return false
			}
		}
		return true
	}
	return false
}

// Check only a stock-size disc and its header. A trimmed image can be
// playable but we can't establish completeness from a short FTP read.
func meleeISOInPlace(fs vitaFiles, drive bool) bool {
	paths := []string{"ux0:data/melee-hd/GALE01.iso", "ux0:data/melee/GALE01.iso"}
	if !drive {
		if fs.exists("uma0:data/melee-hd/game") || fs.exists("imc0:data/melee-hd/game") {
			return false
		}
		paths = []string{paths[0], "uma0:data/melee-hd/GALE01.iso", "imc0:data/melee-hd/GALE01.iso", paths[1], "uma0:data/melee/GALE01.iso"}
	}
	for _, p := range paths {
		size, found, err := fs.size(p)
		if err != nil {
			return false
		}
		if !found {
			continue
		}
		if size != 1459978240 {
			return false
		}
		h, err := fs.read(p, 0x440)
		return err == nil && stockMeleeISO(h, size)
	}
	return false
}

func stockMeleeISO(h []byte, size int64) bool {
	if size != 1459978240 || len(h) != 0x440 || string(h[:6]) != "GALE01" || h[7] != 2 || binary.BigEndian.Uint32(h[0x1c:]) != 0xc2339f3d {
		return false
	}
	offset := int64(binary.BigEndian.Uint32(h[0x424:]))
	length := int64(binary.BigEndian.Uint32(h[0x428:]))
	return offset >= 0x440 && length >= 12 && length <= 16<<20 && offset+length <= size
}

// markerName is written next to prepared game data once it is all on the Vita.
const markerName = ".cboc-prepared"

// PreparedTag identifies a need's prepared data (game and recipe).
func PreparedTag(in *release.Input) string {
	spec, _ := json.Marshal(in.Prepare)
	h := sha256.Sum256(append([]byte(in.GameID+"|"), spec...))
	return hex.EncodeToString(h[:16])
}
