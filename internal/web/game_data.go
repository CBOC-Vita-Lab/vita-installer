package web

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/install"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

// Recheck after queueing; don't silently send new files that weren't in
// the selection the player reviewed.
func checkDataSelection(r *release.Release) (*GameData, error) {
	if len(r.ExtraData) == 0 {
		return nil, errors.New("choose the data folder again")
	}
	dir, _, _ := strings.Cut(strings.TrimPrefix(r.ExtraData[0].Remote, "ux0:data/"), "/")
	next, err := scanGameData(r.ExtraRoot, dir)
	if err != nil {
		return nil, err
	}
	if next.root != r.ExtraRoot {
		return nil, errors.New("data folder moved; select it again")
	}
	if len(next.inventory) == len(r.ExtraData) {
		same := true
		for i, f := range next.inventory {
			if f != r.ExtraData[i] {
				same = false
				break
			}
		}
		if same {
			return nil, nil
		}
	}
	return next, errors.New("the data folder changed. Review the new file count and size, then press Install again")
}

// GameData describes a folder explicitly paired with one standalone app.
// Local paths stay private. Only the queued release receives its file list.
type GameData struct {
	Folder      string `json:"folder"`
	Destination string `json:"destination"`
	Files       int    `json:"files"`
	Bytes       int64  `json:"bytes"`
	root        string
	inventory   []release.Bundled
}

var gameFolderName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_. -]{0,63}$`)

// SetGameData replaces the selection only after the whole folder has been
// checked. Two empty strings detach it; this never removes files on the Vita.
func (a *App) SetGameData(itemID, folder, destination string) error {
	if err := a.beginLoad(); err != nil {
		return err
	}
	defer a.endLoad()
	a.mu.Lock()
	it := a.findItem(itemID)
	allowed := it != nil && it.ManualData && it.Status != "working" && it.Status != "queued"
	a.mu.Unlock()
	if !allowed {
		return errors.New("choose a standalone VPK before adding game data")
	}
	var data *GameData
	var err error
	if folder != "" || destination != "" {
		data, err = scanGameData(folder, destination)
		if err != nil {
			return err
		}
	}
	a.update(func(s *State) {
		if a.findItem(itemID) != it {
			err = errors.New("that game is no longer in the list")
			return
		}
		it.GameData = data
		it.Status, it.Error, it.Result, it.Launched = "", "", nil, false
		setStatus(it)
	})
	return err
}

func scanGameData(folder, destination string) (*GameData, error) {
	root := filepath.Clean(folder)
	name := filepath.Base(root)
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() || !filepath.IsAbs(root) || filepath.Dir(root) == root || strings.HasPrefix(name, ".") {
		return nil, errors.New("choose the extracted game data folder")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	if destination == "" {
		destination = name
	}
	remote := "ux0:data/" + destination
	if !gameFolderName.MatchString(destination) || strings.HasSuffix(destination, ".") ||
		strings.HasSuffix(destination, " ") || strings.EqualFold(remote, install.Staging) {
		return nil, errors.New("enter just the game's folder name under ux0:data, not a path")
	}
	data := &GameData{Folder: name, Destination: remote, root: root}
	seen := make(map[string]struct{})
	err = filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || p == root {
			return err
		}
		n := entry.Name()
		if strings.HasPrefix(n, ".") || n == "__MACOSX" {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if strings.IndexFunc(n, unicode.IsControl) >= 0 || strings.ContainsAny(n, "\\:*?\"<>|") ||
			strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ") {
			return fmt.Errorf("unsupported Vita file name: %q", n)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || !filepath.IsLocal(rel) {
			return errors.New("invalid path in game data")
		}
		// The Vita's memory card may fold case even when the computer doesn't.
		key := strings.ToLower(rel)
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("duplicate game data path: %s", rel)
		}
		seen[key] = struct{}{}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		data.inventory = append(data.inventory, release.Bundled{Local: p, Remote: remote + "/" + filepath.ToSlash(rel), Size: info.Size()})
		data.Bytes += info.Size()
		return nil
	})
	if err != nil {
		return nil, err
	}
	data.Files = len(data.inventory)
	if data.Files == 0 {
		return nil, errors.New("no game data files found in that folder")
	}
	return data, nil
}
