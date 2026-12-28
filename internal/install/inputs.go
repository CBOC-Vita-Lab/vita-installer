package install

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/prep"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/vita"
)

// CheckInput validates the file or folder chosen for in and records the result.
func CheckInput(in *release.Input, path string) {
	in.Path, in.State, in.Message, in.Bytes = path, "", "", 0
	if path == "" {
		return
	}
	if in.Type == release.NeedConsent {
		if path == "yes" {
			in.State, in.Message = "ok", "Allowed."
		}
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		in.State, in.Message = "error", "This file cannot be opened."
		return
	}
	fail := func(msg string) { in.State, in.Message = "error", msg }
	switch in.Type {
	case release.NeedParty, release.NeedNHL:
		files, err := portFiles(in, path)
		if err != nil {
			fail(capital(err.Error()))
			return
		}
		for _, file := range files {
			in.Bytes += file.size
		}
		in.State = "ok"
		in.Message = "Game " + in.GameID + " found. Copies directly to the Vita."
	case release.NeedWiiDisc, release.NeedGCDisc:
		d, err := prep.IdentifyDisc(path)
		if err != nil {
			fail(capital(err.Error()) + ".")
			return
		}
		if err := prep.CheckDisc(d, in.GameID, in.Revision); err != nil {
			fail(capital(err.Error()) + ".")
			return
		}
		if d.Folder && len(in.Verify) > 0 {
			if err := prep.VerifyFiles(d.Root, in.Verify); err != nil {
				fail(capital(err.Error()) + ".")
				return
			}
		}
		in.State = "ok"
		if d.Folder {
			in.Bytes = treeSize(filepath.Join(d.Root, "sys")) + treeSize(filepath.Join(d.Root, "files"))
		} else {
			in.Bytes = st.Size()
		}
		if d.Folder {
			in.Message = "Extracted game " + d.GameID + " found."
		} else if directMelee(in, st.Size()) {
			in.Message = "USA 1.02 ISO found. Melee can read it directly."
		} else {
			in.Message = "Game " + d.GameID + " found. It will be unpacked automatically."
		}
	case release.NeedPSPISO:
		if st.IsDir() {
			fail("Choose the .iso file, not a folder.")
			return
		}
		id, err := prep.PSPGameID(path)
		if err != nil {
			fail(capital(err.Error()) + ".")
			return
		}
		if in.GameID != "" && !strings.EqualFold(strings.ReplaceAll(id, "-", ""), strings.ReplaceAll(in.GameID, "-", "")) {
			fail("This is " + id + ", but this release needs " + in.GameID + ".")
			return
		}
		in.State, in.Message, in.Bytes = "ok", "Game "+id+" found.", st.Size()
		if in.Check != nil {
			if msg := checkISO(path, in.Check); msg != "" {
				fail(msg)
				return
			}
			in.Message = "Game " + id + " found and checked."
		}
	case release.NeedBuiltApp:
		if st.IsDir() {
			fail("Choose the .vpk file, not a folder.")
			return
		}
		app, err := vita.OpenVPK(path)
		if err != nil {
			fail("This is not a Vita app (.vpk).")
			return
		}
		if in.GameID != "" && app.TitleID != in.GameID {
			fail("This app is " + app.TitleID + ", but this release is " + in.GameID + ".")
			return
		}
		in.State, in.Message, in.Bytes = "ok", "App found. The build is skipped.", 0
	case release.NeedShader:
		src, err := findShader(path)
		if err != nil {
			fail(err.Error())
			return
		}
		in.State, in.Message, in.Bytes = "ok", "Shader compiler found."+whatSuffix(src), src.size
	case release.NeedFile:
		src, err := findFileSource(in, path)
		if err != nil {
			fail(capital(err.Error()) + ".")
			return
		}
		if in.MaxBytes > 0 && src.size > in.MaxBytes {
			fail("This file is too big for this (" + human(src.size) + ", at most " + human(in.MaxBytes) + "). " + capital(in.Help) + ".")
			return
		}
		in.State, in.Bytes, in.Message = "ok", src.size, src.what()
	case release.NeedFolder:
		if !st.IsDir() {
			fail("Choose a folder.")
			return
		}
		in.State, in.Bytes = "ok", treeSize(path)
	case release.NeedFiles:
		files := listFiles(path, in.Ext)
		n := len(files)
		for _, f := range files {
			in.Bytes += treeSize(f)
		}
		if n == 0 {
			fail("No matching files were found.")
			return
		}
		in.State = "ok"
		if n == 1 {
			in.Message = "1 file will be copied."
		} else {
			in.Message = itoa(n) + " files will be copied."
		}
	}
}

// checkISO reads the file the release names inside a disc image and compares
// its hash. It returns what to tell the player, or "" when the image is the
// right one.
func checkISO(path string, c *release.ISOCheck) string {
	sum, err := prep.PSPFileSHA256(path, c.File)
	switch {
	case err == nil && strings.EqualFold(sum, c.SHA256):
		return ""
	case err == nil, errors.Is(err, prep.ErrNotInISO):
		if c.Message != "" {
			return c.Message
		}
		return "This is not the version of the game this release needs."
	case errors.Is(err, prep.ErrNotPSPISO):
		return capital(err.Error()) + "."
	default:
		return "This disc image is damaged or incomplete. Make a new copy of your disc and try again."
	}
}

// shaderName is the file vitaGL games look for.
const shaderName = "libshacccg.suprx"

// shaderInput describes the shader compiler as a file to look for, so it can
// be taken out of a ZIP or found in a folder like any other file.
func shaderInput() *release.Input {
	return &release.Input{Need: release.Need{Type: release.NeedFile, Names: []string{shaderName}, Ext: []string{".suprx"}}}
}

// findShader finds libshacccg.suprx in what the player chose: the file, a ZIP
// that holds it, or a folder that holds it.
func findShader(path string) (*fileSource, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, errors.New("This file cannot be opened.")
	}
	bad := errors.New("Choose the file named libshacccg.suprx, or a ZIP or folder that contains it.")
	if !st.IsDir() && !isZip(path) {
		if !strings.EqualFold(filepath.Base(path), shaderName) || st.Size() < 100<<10 {
			return nil, bad
		}
		return &fileSource{path: path, size: st.Size()}, nil
	}
	src, err := findFileSource(shaderInput(), path)
	if err != nil || len(src.parts) > 0 {
		return nil, bad
	}
	name := filepath.Base(src.path)
	if src.member != "" {
		name = filepath.Base(src.member)
	}
	if !strings.EqualFold(name, shaderName) || src.size < 100<<10 {
		return nil, bad
	}
	return src, nil
}

func whatSuffix(s *fileSource) string {
	if w := s.what(); w != "" {
		return " " + w
	}
	return ""
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func extOK(path string, exts []string) bool {
	if len(exts) == 0 {
		return true
	}
	e := strings.ToLower(filepath.Ext(path))
	for _, x := range exts {
		if strings.ToLower(x) == e {
			return true
		}
	}
	return false
}

// listFiles returns path itself, or matching files directly inside the folder.
func listFiles(path string, exts []string) []string {
	matches := func(p string) bool {
		// A folder of Mega Drive games may also contain README.md.
		if strings.EqualFold(filepath.Ext(p), ".md") && len(exts) > 0 && extOK(".gen", exts) {
			f, err := os.Open(p)
			if err != nil {
				return false
			}
			defer f.Close()
			var header [5]byte
			_, err = f.ReadAt(header[:], 0x100)
			return err == nil && (string(header[:4]) == "SEGA" || string(header[:]) == " SEGA")
		}
		return true
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if !st.IsDir() {
		if extOK(path, exts) {
			return []string{path}
		}
		return nil
	}
	entries, _ := os.ReadDir(path)
	var out []string
	for _, e := range entries {
		p := filepath.Join(path, e.Name())
		if !strings.HasPrefix(e.Name(), ".") && extOK(p, exts) {
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && matches(p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// AutoFind fills unset inputs with matching files found next to the release
// (the release folder, its parent, and their direct subfolders).
func AutoFind(r *release.Release, extra ...string) {
	dirs := append([]string{r.Root, filepath.Dir(r.Root)}, extra...)
	var candidates []string
	seen := map[string]bool{}
	for _, d := range dirs {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		candidates = append(candidates, d)
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := filepath.Join(d, e.Name())
			candidates = append(candidates, p)
			if e.IsDir() && len(candidates) < 400 {
				sub, _ := os.ReadDir(p)
				for _, s := range sub {
					if !strings.HasPrefix(s.Name(), ".") {
						candidates = append(candidates, filepath.Join(p, s.Name()))
					}
				}
			}
		}
	}
	for _, in := range r.Inputs {
		if in.Path != "" || in.State == "skip" {
			continue
		}
		for _, c := range candidates {
			if !plausible(in, c) {
				continue
			}
			probe := *in
			CheckInput(&probe, c)
			if probe.State == "ok" {
				*in = probe
				break
			}
		}
	}
}

func plausible(in *release.Input, path string) bool {
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	name := strings.ToLower(filepath.Base(path))
	switch in.Type {
	case release.NeedWiiDisc, release.NeedGCDisc:
		if st.IsDir() {
			_, err := prep.FindExtractedRoot(path)
			return err == nil
		}
		return prep.IsDiscImage(name)
	case release.NeedPSPISO:
		return !st.IsDir() && strings.HasSuffix(name, ".iso")
	case release.NeedShader:
		return name == "libshacccg.suprx"
	case release.NeedFile:
		if st.IsDir() {
			return false
		}
		if in.Magic != "" { // known by its contents, whatever it is called
			if m := rePart.FindStringSubmatch(name); m != nil {
				n, _ := strconv.Atoi(m[2])
				return n <= 1
			}
			return !strings.HasSuffix(name, ".vpk") && !strings.HasSuffix(name, ".iso") && st.Size() >= int64(len(in.Magic))
		}
		if len(in.Names) > 0 {
			for _, n := range in.Names {
				if strings.EqualFold(n, name) {
					return true
				}
			}
			return false
		}
		return name == strings.ToLower(filepath.Base(in.To))
	}
	return false
}

func treeSize(p string) int64 {
	var n int64
	filepath.Walk(p, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			n += info.Size()
		}
		return nil
	})
	return n
}
