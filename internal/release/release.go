// Package release turns whatever the player chose (a VPK, a release ZIP, a
// folder) into a list of installable apps and the files that go with them.
package release

import (
	"archive/zip"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/art"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/vita"
)

// Release is one app to install.
type Release struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	TitleID         string     `json:"titleId"`
	Version         string     `json:"version"`
	Source          string     `json:"source"`         // file or folder name the player chose
	Repo            string     `json:"repo,omitempty"` // GitHub owner/repo it was downloaded from
	Tag             string     `json:"tag,omitempty"`  // and that release's tag
	App             *vita.App  `json:"app"`
	VPK             string     `json:"-"`
	Root            string     `json:"-"` // folder the release's relative paths start from
	Copies          []Bundled  `json:"-"`
	ExtraData       []Bundled  `json:"-"`                         // player-selected files for a standalone app
	ExtraRoot       string     `json:"-"`                         // local root of the selection; never exposed by the API
	ManualData      bool       `json:"manualData,omitempty"`      // no known recipe or unambiguous bundled data
	PreserveBundled bool       `json:"preserveBundled,omitempty"` // only add missing files for an undeclared data folder
	Bundled         int64      `json:"bundledBytes"`              // size of bundled data files
	Inputs          []*Input   `json:"inputs"`
	Keep            []string   `json:"keep,omitempty"`
	Notes           string     `json:"notes,omitempty"`
	Held            string     `json:"held,omitempty"`
	Warning         string     `json:"warning,omitempty"`
	Art             art.Choice `json:"-"`               // the player's own bubble and LiveArea pictures
	Build           *Build     `json:"build,omitempty"` // the app is built on the player's computer (VPK is empty until then)
	// BuildBlock is set when the game can't be built on this computer (no
	// build tools for it, or macOS too old). The player can still give an app
	// built elsewhere.
	BuildBlock string `json:"buildBlock,omitempty"`
}

// BuildConsentID is the ID of the permission the player gives before a
// release builds its app on their computer.
const BuildConsentID = "allow-build"

// Bundled is a file shipped in the release that is copied to the Vita.
type Bundled struct {
	Local  string
	Remote string
	Size   int64
}

// Load reads path. work is a scratch folder for unpacking ZIPs.
func Load(path, work string) ([]*Release, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s", filepath.Base(path))
	}
	if st.IsDir() {
		return loadFolder(path, filepath.Base(path))
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("choose a Vita app (.vpk), release ZIP or folder")
	}
	if strings.EqualFold(filepath.Ext(path), ".json") {
		name := filepath.Base(path)
		if !strings.EqualFold(name, ManifestName) && !strings.EqualFold(name, "cboc-release.json") && !LooksLikeManifest(path) {
			return nil, fmt.Errorf("%s is not a Vita release file. Choose a compiled .vpk or install ZIP from Releases", name)
		}
		return loadFolder(filepath.Dir(path), filepath.Base(filepath.Dir(path)))
	}
	// Decide by what the file is, not by its name: a VPK is a ZIP with
	// both sce_sys/param.sfo and eboot.bin at the root.
	if !isZip(path) {
		name := filepath.Base(path)
		switch strings.ToLower(filepath.Ext(name)) {
		case ".vpk", ".zip":
			return nil, fmt.Errorf("%s is not a readable Vita app or ZIP. Download the complete file again from Releases", name)
		case ".iso", ".gcm", ".rvz", ".wbfs", ".wia", ".ciso", ".gcz", ".rom", ".gba", ".gb", ".gbc", ".sfc", ".nes", ".smc", ".n64", ".bin", ".cue", ".chd", ".nds", ".apk":
			return nil, fmt.Errorf("%s is game data, not a Vita app. Open the port or emulator VPK first, then add your own game files on its card", name)
		case ".rar", ".7z", ".gz", ".tar", ".xz":
			return nil, fmt.Errorf("extract %s on your computer first, then choose the folder containing the .vpk", name)
		default:
			return nil, fmt.Errorf("%s is not a Vita app. Choose a .vpk file, a release .zip or its folder", name)
		}
	}
	if isVPKZip(path) {
		return loadVPK(path)
	}
	dir, err := unpack(path, work)
	if err != nil {
		return nil, err
	}
	return loadFolder(dir, filepath.Base(path))
}

// isZip reports whether path starts like a ZIP file.
func isZip(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 4)
	n, _ := io.ReadFull(f, b)
	return n == 4 && string(b) == "PK\x03\x04"
}

func isVPKZip(path string) bool {
	z, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer z.Close()
	var sfo, eboot bool
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		sfo = sfo || strings.EqualFold(f.Name, "sce_sys/param.sfo")
		eboot = eboot || strings.EqualFold(f.Name, "eboot.bin")
		if sfo && eboot {
			return true
		}
	}
	return false
}

func idFor(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:6])
}

// unpack extracts a release ZIP once into work/<hash>; repeated loads reuse it.
func unpack(path, work string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(work, "releases", idFor(fmt.Sprintf("%s|%d|%d", path, st.Size(), st.ModTime().UnixNano())))
	if _, err := os.Stat(filepath.Join(dir, ".complete")); err == nil {
		return dir, nil
	}
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", fmt.Errorf("%s is not a valid ZIP file. Download the complete VPK or install ZIP from Releases again", filepath.Base(path))
	}
	z.Close()
	if err := vita.ExtractZip(path, dir, nil); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, ".complete"), nil, 0o644); err != nil {
		return "", err
	}
	return dir, nil
}

// An unsupported release recipe for a different title in Downloads
// should not block opening a VPK. Never ignore an ambiguous or matching
// recipe: it may contain a checksum or put installation on hold.
func foreignManifest(file, vpk, title string) bool {
	b, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	var hint struct {
		TitleID, VPK string
		Package      struct{ Path string }
	}
	if json.Unmarshal(b, &hint) != nil || !vita.ValidTitleID(hint.TitleID) || hint.TitleID == title {
		return false
	}
	return !strings.EqualFold(filepath.Base(hint.VPK), filepath.Base(vpk)) &&
		!strings.EqualFold(filepath.Base(hint.Package.Path), filepath.Base(vpk))
}

func openApp(file string) (*vita.App, error) {
	app, err := vita.OpenVPK(file)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s: %w. Download the original VPK again from Releases", filepath.Base(file), err)
	}
	return app, nil
}

func loadVPK(path string) ([]*Release, error) {
	app, err := openApp(path)
	if err != nil {
		return nil, err
	}
	// Downloads may also contain another game's release file. Only apply
	// a matching sidecar, and never retry a failed checksum as a bare app.
	dir := filepath.Dir(path)
	for _, name := range []string{ManifestName, "cboc-release.json"} {
		sidecar := filepath.Join(dir, name)
		m, err := readManifest(sidecar)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			if foreignManifest(sidecar, path, app.TitleID) {
				continue
			}
			return nil, fmt.Errorf("cannot read %s: %w. If it belongs to a different game, open this VPK in a folder of its own", name, err)
		}
		if m.Build != nil && m.VPK == "" {
			continue
		}
		if m.VPK == "" && m.TitleID == "" && m.VPKSHA256 == "" {
			// A nameless manifest can only describe a single adjacent VPK.
			files, err := os.ReadDir(dir)
			if err != nil {
				return nil, err
			}
			others := false
			for _, f := range files {
				if !f.IsDir() && strings.EqualFold(filepath.Ext(f.Name()), ".vpk") && f.Name() != filepath.Base(path) {
					others = true
					break
				}
			}
			if others {
				continue
			}
		}
		if m.VPK != "" && !strings.EqualFold(filepath.Base(m.VPK), filepath.Base(path)) && m.TitleID != app.TitleID {
			if m.VPKSHA256 == "" {
				continue
			}
			sum, err := sha256File(path)
			if err != nil || !strings.EqualFold(sum, m.VPKSHA256) {
				continue
			}
		}
		if m.VPK == "" && m.TitleID != "" && m.TitleID != app.TitleID {
			continue
		}
		r, err := fromManifest(m, dir, path, filepath.Base(path))
		if err != nil {
			return nil, err
		}
		return []*Release{r}, nil
	}
	r, err := standalone(app, path, filepath.Base(path), false)
	if err != nil {
		return nil, err
	}
	return []*Release{r}, nil
}

var skipDirs = map[string]bool{".git": true, "node_modules": true, "__MACOSX": true, "src": true, "source": true, "native": true, "renderer": true, "licenses": true, "tests": true}

// loadFolder finds every VPK (and manifest) up to a few levels deep.
func loadFolder(root, source string) ([]*Release, error) {
	var vpks, manifests, guessed []string
	count := 0
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			count++
			if count > 50000 {
				return
			}
			p := filepath.Join(dir, e.Name())
			if e.IsDir() {
				if depth < 8 && !skipDirs[e.Name()] && !strings.HasPrefix(e.Name(), ".") {
					walk(p, depth+1)
				}
				continue
			}
			low := strings.ToLower(e.Name())
			switch {
			case strings.HasPrefix(low, "._") || !e.Type().IsRegular():
			case strings.HasSuffix(low, ".vpk"):
				vpks = append(vpks, p)
			case mayBeVPK(low) && isZip(p) && isVPKZip(p):
				vpks = append(vpks, p) // a VPK under another name
			case low == ManifestName || low == "cboc-release.json":
				manifests = append(manifests, p)
			case depth <= 1 && strings.HasSuffix(low, ".json") && LooksLikeManifest(p):
				guessed = append(guessed, p) // a release file under another name
			}
		}
	}
	root = filepath.Clean(root)
	walk(root, 0)
	if count > 50000 {
		return nil, fmt.Errorf("too many files in %s. Choose the folder containing just the port or open its .vpk directly", source)
	}
	sort.Strings(vpks)
	sort.Slice(manifests, func(i, j int) bool { // vita-install.json wins over cboc-release.json in the same folder
		di, dj := filepath.Dir(manifests[i]), filepath.Dir(manifests[j])
		if di != dj {
			return di < dj
		}
		return strings.EqualFold(filepath.Base(manifests[i]), ManifestName) && !strings.EqualFold(filepath.Base(manifests[j]), ManifestName)
	})
	// A renamed release file is used only where no regular one exists.
	have := map[string]bool{}
	for _, m := range manifests {
		have[filepath.Dir(m)] = true
	}
	sort.Strings(guessed)
	for _, g := range guessed {
		if !have[filepath.Dir(g)] {
			manifests = append(manifests, g)
			have[filepath.Dir(g)] = true
		}
	}
	var out []*Release
	// Match within the nearest release only. In particular, never retry
	// a child VPK as a bare app after its parent's manifest failed.
	candidatesByDir := map[string][]string{}
	var loose []string
	for _, p := range vpks {
		for dir := filepath.Dir(p); ; dir = filepath.Dir(dir) {
			if have[dir] {
				candidatesByDir[dir] = append(candidatesByDir[dir], p)
				break
			}
			if dir == root || filepath.Dir(dir) == dir {
				loose = append(loose, p)
				break
			}
		}
	}
	claimed := map[string]bool{}
	claimedTitle := map[string]bool{}
	doneDirs := map[string]bool{}
	var firstErr error
	for _, mf := range manifests {
		dir := filepath.Dir(mf)
		if doneDirs[dir] {
			continue
		}
		doneDirs[dir] = true
		candidates := candidatesByDir[dir]
		m, err := readManifest(mf)
		if err != nil {
			if len(candidates) == 0 && len(loose) > 0 {
				return nil, fmt.Errorf("cannot match %s to the apps in this package: %w. Choose one complete release at a time", filepath.Base(mf), err)
			}
			for _, p := range candidates {
				claimed[p] = true
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		vpk := ""
		if m.VPK != "" {
			if !filepath.IsLocal(filepath.FromSlash(m.VPK)) || !vita.SafeName(m.VPK) {
				return nil, fmt.Errorf("%s has an invalid app path", filepath.Base(mf))
			}
			vpk = filepath.Join(dir, filepath.FromSlash(m.VPK))
			if st, err := os.Lstat(vpk); err != nil || !st.Mode().IsRegular() {
				vpk = findByName(candidates, filepath.Base(m.VPK))
			}
		} else if m.Build == nil {
			for _, v := range candidates { // the only VPK next to the manifest
				if filepath.Dir(v) == dir {
					if vpk != "" {
						vpk = ""
						break
					}
					vpk = v
				}
			}
		}
		if vpk == "" && (m.Build == nil || m.VPK != "") {
			// Renamed? Find it by its checksum, then by its title ID.
			vpk = findVPK(candidates, m)
		}
		if vpk == "" && m.Build == nil && len(loose) != 0 {
			// A ZIP can ship meta/vita-install.json and its VPK in
			// sibling directories. Don't guess or inherit meta/data/.
			vpk, err = matchLooseApp(loose, m)
			if err != nil {
				return nil, err
			}
			if vpk != "" {
				if claimed[vpk] {
					return nil, fmt.Errorf("multiple release files describe %s; choose one release at a time", filepath.Base(vpk))
				}
				if m.Copy == nil {
					m.Copy = []Copy{}
				}
			}
		}
		if vpk == "" && m.Build == nil {
			if m.VPKSHA256 != "" && m.TitleID == "" {
				for _, p := range candidates {
					claimed[p] = true
				}
			}
			if firstErr == nil {
				firstErr = fmt.Errorf("the release's app (%s) is missing; download the complete release ZIP", m.VPK)
			}
			continue
		}
		if vpk != "" {
			claimed[vpk] = true
			// Case-insensitive filesystems can spell the same path
			// differently in the ZIP index and the manifest.
			if st, e := os.Stat(vpk); e == nil {
				for _, p := range candidates {
					if info, e := os.Stat(p); e == nil && os.SameFile(st, info) {
						claimed[p] = true
					}
				}
			}
		}
		r, err := fromManifest(m, dir, vpk, source)
		if err != nil {
			// Also block 'port (1).vpk' copies of the rejected app.
			if app, e := vita.OpenVPK(vpk); e == nil {
				claimedTitle[app.TitleID] = true
			}
			if m.TitleID != "" {
				claimedTitle[m.TitleID] = true
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if vpk != "" {
			claimedTitle[r.TitleID] = true
		}
		out = append(out, r)
	}
	for _, v := range vpks {
		if claimed[v] {
			continue
		}
		app, err := openApp(v)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if claimedTitle[app.TitleID] {
			continue
		}
		r, err := standalone(app, v, source, true)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		if strings.EqualFold(filepath.Ext(source), ".vpk") {
			return nil, fmt.Errorf("%s is missing eboot.bin or sce_sys/param.sfo. Download the complete Vita app again", source)
		}
		return nil, fmt.Errorf("no Vita app (.vpk) was found in %s. Choose a compiled VPK or install ZIP from Releases, not source code or game data", source)
	}
	out = dedupe(out)
	assignImplicitData(out)
	if firstErr != nil {
		out[0].Notes = strings.TrimSpace(out[0].Notes + " Another app or release file was skipped: " + firstErr.Error())
	}
	return out, nil
}

// dedupe keeps one release per title ID: the newest by app version.
func dedupe(rs []*Release) []*Release {
	best := map[string]*Release{}
	var order []string
	for _, r := range rs {
		cur, ok := best[r.TitleID]
		if !ok {
			order = append(order, r.TitleID)
			best[r.TitleID] = r
			continue
		}
		if r.ManualData != cur.ManualData {
			// A declared recipe takes precedence over a loose copy.
			if cur.ManualData {
				best[r.TitleID] = r
			}
		} else if newerApp(r.Version, cur.Version) || r.Version == cur.Version && len(r.Inputs) > len(cur.Inputs) {
			best[r.TitleID] = r
		}
	}
	out := make([]*Release, 0, len(order))
	for _, id := range order {
		out = append(out, best[id])
	}
	return out
}

func newerApp(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		m, e1 := strconv.Atoi(x[i])
		n, e2 := strconv.Atoi(y[i])
		if e1 != nil || e2 != nil {
			return a > b
		}
		if m != n {
			return m > n
		}
	}
	return len(x) > len(y)
}

// mayBeVPK reports whether a file with this name could be a renamed VPK
// (worth a look inside): ZIPs and files with no or unknown extensions.
func mayBeVPK(low string) bool {
	switch filepath.Ext(low) {
	case ".zip", "", ".bin", ".pkg", ".app", ".game":
		return true
	}
	return false
}

// Match outside the release folder only with positive identification.
// fromManifest still verifies the chosen file against all declared fields.
func matchLooseApp(paths []string, m *Manifest) (string, error) {
	if m.VPK == "" && m.TitleID == "" && m.VPKSHA256 == "" {
		return "", fmt.Errorf("a release file in a different folder does not identify its VPK. Choose a complete release folder")
	}
	match := ""
	for _, p := range paths {
		ok := m.VPK != "" && strings.EqualFold(filepath.Base(p), filepath.Base(m.VPK))
		if !ok && m.TitleID != "" {
			app, err := vita.OpenVPK(p)
			ok = err == nil && app.TitleID == m.TitleID
		}
		if !ok && m.VPKSHA256 != "" {
			sum, err := sha256File(p)
			ok = err == nil && strings.EqualFold(sum, m.VPKSHA256)
		}
		if ok {
			if match != "" {
				return "", fmt.Errorf("multiple VPKs match this release file; choose one complete release at a time")
			}
			match = p
		}
	}
	if match == "" && m.TitleID == "" && m.VPKSHA256 != "" {
		return "", fmt.Errorf("no VPK matches the release checksum; download the complete release ZIP")
	}
	return match, nil
}

// findVPK picks the manifest's app among vpks when its name does not match:
// by checksum, then by title ID, then the only one left.
func findVPK(free []string, m *Manifest) string {
	if m.VPKSHA256 != "" {
		for _, v := range free {
			if sum, err := sha256File(v); err == nil && strings.EqualFold(sum, m.VPKSHA256) {
				return v
			}
		}
	}
	if m.TitleID != "" {
		for _, v := range free {
			if app, err := vita.OpenVPK(v); err == nil && app.TitleID == m.TitleID {
				return v
			}
		}
	}
	if len(free) == 1 && m.VPKSHA256 == "" && m.TitleID == "" {
		return free[0]
	}
	return ""
}

func findByName(paths []string, name string) string {
	for _, p := range paths {
		if strings.EqualFold(filepath.Base(p), name) {
			return p
		}
	}
	return ""
}

func fromManifest(m *Manifest, dir, vpk, source string) (*Release, error) {
	var app *vita.App
	id := idFor(vpk)
	if vpk != "" {
		if m.VPKSHA256 != "" {
			if sum, err := sha256File(vpk); err != nil {
				return nil, err
			} else if !strings.EqualFold(sum, m.VPKSHA256) {
				return nil, fmt.Errorf("%s is damaged or incomplete (checksum mismatch); download it again", filepath.Base(vpk))
			}
		}
		var err error
		if app, err = openApp(vpk); err != nil {
			return nil, err
		}
		if m.TitleID != "" && m.TitleID != app.TitleID {
			return nil, fmt.Errorf("%s is %s, but its release says %s", filepath.Base(vpk), app.TitleID, m.TitleID)
		}
	} else {
		// Built on the player's computer: all that is known before the build
		// is what the release file says.
		title := m.Name
		if title == "" {
			title = m.TitleID
		}
		app = &vita.App{TitleID: m.TitleID, Title: title}
		id = idFor(filepath.Join(dir, ManifestName) + "|" + m.TitleID)
	}
	name := m.Name
	if name == "" {
		name = app.Title
	}
	r := &Release{ID: id, Name: name, TitleID: app.TitleID, Version: app.Version, Source: source, App: app, VPK: vpk, Root: dir, Keep: m.Keep, Notes: m.Notes, Held: m.Held, Build: m.Build}
	if m.Copy == nil {
		r.Copies = defaultCopies(dir)
	} else {
		for _, c := range m.Copy {
			r.Copies = append(r.Copies, expand(filepath.Join(dir, filepath.FromSlash(c.From)), c.To)...)
		}
	}
	tool := false
	for _, n := range m.Needs {
		r.Inputs = append(r.Inputs, &Input{Need: n})
		tool = tool || n.RunsTool()
	}
	if m.Build != nil {
		r.BuildBlock = m.Build.Blocked(name, CurrentHost())
		built := Need{ID: BuiltAppID, Type: NeedBuiltApp, GameID: app.TitleID, Optional: true,
			Label: "Already built it? Choose the " + m.Build.App,
			Help:  "Skips the build. Use an app you built earlier with the " + m.Build.Run + " program from the release"}
		if r.BuildBlock != "" {
			built.Optional = false
			built.Label = "Choose the " + m.Build.App + " you built on another computer"
			built.Help = "Build it on a computer that can, with the " + m.Build.Run + " program from the release, then choose the " + m.Build.App + " it makes"
		} else {
			r.Inputs = append(r.Inputs, &Input{Need: Need{ID: BuildConsentID, Type: NeedConsent,
				Label: "Allow building the game on this computer from your own disc",
				Help:  m.Build.consentHelp()}, Auto: true})
		}
		r.Inputs = append(r.Inputs, &Input{Need: built, Auto: true})
	}
	if tool {
		r.Inputs = append(r.Inputs, &Input{Need: Need{ID: "allow-tool", Type: NeedConsent,
			Label: "Allow this release's converter to run on this computer",
			Help:  "It prepares your game files for the Vita. Only allow releases you trust."}, Auto: true})
	}
	r.finish()
	r.addShaderNeed()
	return r, nil
}

func (r *Release) finish() {
	var kept []Bundled
	for _, c := range r.Copies {
		if !r.IsKept(c.Remote) {
			kept = append(kept, c)
			r.Bundled += c.Size
		}
	}
	r.Copies = kept
}

// addShaderNeed asks for the shader compiler when the app appears to use it,
// even if the release does not say so. It is skipped automatically when the
// Vita already has it.
func (r *Release) addShaderNeed() {
	if r.TitleID == "NHL300001" {
		return
	} // this port ships precompiled shaders
	for _, in := range r.Inputs {
		if in.Type == NeedShader {
			return
		}
	}
	if r.App != nil && r.App.UsesShaders {
		r.Inputs = append(r.Inputs, &Input{Need: Need{ID: "shader", Type: NeedShader, Label: "Shader compiler (libshacccg.suprx)", To: ShaderPath, Optional: true, Help: ShaderOptionalHelp}, Auto: true})
	}
}

// IsKept reports whether a Vita path is protected by the release.
func (r *Release) IsKept(remote string) bool {
	for _, k := range r.Keep {
		k = strings.TrimSuffix(k, "/")
		if remote == k || strings.HasPrefix(remote, k+"/") {
			return true
		}
	}
	return false
}

// defaultCopies maps ux0/, ur0/data/ and data/ folders next to a VPK.
func defaultCopies(dir string) []Bundled {
	var out []Bundled
	out = append(out, expand(filepath.Join(dir, "ux0"), "ux0:")...)
	out = append(out, expand(filepath.Join(dir, "ur0", "data"), "ur0:data")...)
	out = append(out, expand(filepath.Join(dir, "data"), "ux0:data")...)
	var safe []Bundled
	for _, b := range out {
		low := strings.ToLower(b.Remote)
		// Plugin configuration is never touched automatically.
		if strings.HasPrefix(low, "ux0:tai/") || strings.HasPrefix(low, "ur0:tai/") || strings.HasPrefix(low, "ux0:app/") {
			continue
		}
		safe = append(safe, b)
	}
	return safe
}

// expand lists every file under local (a file or folder) mapped below remote.
func expand(local, remote string) []Bundled {
	st, err := os.Stat(local)
	if err != nil {
		return nil
	}
	remote = strings.TrimSuffix(remote, "/")
	if !st.IsDir() {
		return []Bundled{{Local: local, Remote: remote, Size: st.Size()}}
	}
	var out []Bundled
	filepath.Walk(local, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		name := info.Name()
		if name == ".DS_Store" || strings.HasPrefix(name, "._") || name == "Thumbs.db" || name == "desktop.ini" {
			return nil
		}
		rel, _ := filepath.Rel(local, p)
		sep := "/"
		if strings.HasSuffix(remote, ":") {
			sep = ""
		}
		out = append(out, Bundled{Local: p, Remote: remote + sep + filepath.ToSlash(rel), Size: info.Size()})
		return nil
	})
	return out
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// UsingBuiltApp returns the input holding an app the player built elsewhere,
// when they chose one. The release then builds nothing.
func (r *Release) UsingBuiltApp() *Input {
	if r.Build == nil {
		return nil
	}
	for _, in := range r.Inputs {
		if in.Type == NeedBuiltApp && in.State == "ok" && in.Path != "" {
			return in
		}
	}
	return nil
}

// Unmet returns the first input that still stops the install, or nil. The
// permission to build is not needed when the player brings an app they built
// themselves.
func (r *Release) Unmet() *Input {
	own := r.UsingBuiltApp() != nil
	for _, in := range r.Inputs {
		if own && in.Type == NeedConsent && in.ID == BuildConsentID {
			continue
		}
		if !in.Satisfied() {
			return in
		}
	}
	return nil
}
