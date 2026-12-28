package release

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/vita"
)

// Galaxy 3.2.3 shipped just a VPK and checksums. The SFO still tells us
// which inputs to offer, even if the player renamed the download. Never
// invent build steps or run external tools based on an app's title ID.
func standalone(app *vita.App, path, source string, folder bool) (*Release, error) {
	r := &Release{ID: idFor(path), Name: app.Title, TitleID: app.TitleID, Version: app.Version, Source: source, App: app, VPK: path, Root: filepath.Dir(path)}
	recipe := cbocRelease{TitleID: app.TitleID, Destinations: map[string]string{}}
	disc := func(kind, to string) {
		recipe.Destinations["data"] = to
		recipe.RequiredInputs = []cbocInput{{ID: "game", Kind: kind}, {ID: "shader", Kind: "shader-compiler"}}
	}
	switch app.TitleID {
	case "MP4V00001", "MP5V00001", "NHL300001":
		// The schema-1 defaults below also work without a sidecar.
	case "SMGV00001":
		disc("galaxy-disc", "ux0:data/smg/game")
	case "MSCN00003":
		disc("strikers-disc", "ux0:data/mscharged/game")
	case "MLHD00001":
		disc("melee-disc", "ux0:data/melee-hd/game")
	case "GBAD00001":
		recipe.Destinations["data"] = "ux0:data/GBAdhoc/roms"
		recipe.OptionalInputs = []cbocInput{{ID: "roms", Kind: "roms"}, {ID: "bios", Kind: "gba-bios"}}
		major, minor, _ := strings.Cut(app.Version, ".")
		series, _ := strconv.Atoi(major)
		point, _ := strconv.Atoi(minor)
		if series >= 2 || (series == 1 && point >= 3) {
			recipe.OptionalInputs = append(recipe.OptionalInputs, cbocInput{ID: "snes", Kind: "snes-roms"})
		}
		if series >= 2 {
			for _, id := range []string{"nes", "ws", "md"} {
				recipe.OptionalInputs = append(recipe.OptionalInputs, cbocInput{ID: id, Kind: id + "-roms"})
			}
		}
	case "INFC00001":
		recipe.Destinations["data"] = "ux0:data/infected"
		recipe.RequiredInputs = []cbocInput{{ID: "disc", Kind: "infected-disc"}}
		recipe.OptionalInputs = []cbocInput{{ID: "shader", Kind: "shader-compiler"}}
		r.Notes = "Use your USA 1.02 ISO. The on-device AOT version also needs kubridge. For the desktop build, choose Get in the catalog."
	default:
		// A single selected VPK must not inherit folders from Downloads.
		// Folder loads assign unambiguous data after seeing all apps.
		r.ManualData = true
		r.addShaderNeed()
		return r, nil
	}
	m, err := recipe.manifest()
	if err != nil {
		return nil, err
	}
	if m.Notes != "" {
		r.Notes = m.Notes
	}
	// Known ports use only the chosen files, never unrelated data/ or
	// ux0/ folders next to a bare VPK in Downloads.
	if folder && len(defaultCopies(r.Root)) > 0 {
		r.Notes = strings.TrimSpace(r.Notes + " This folder has extra data but no install instructions. Only the app and the files you select will be installed.")
	}
	for _, n := range m.Needs {
		r.Inputs = append(r.Inputs, &Input{Need: n, Auto: true})
	}
	return r, nil
}
