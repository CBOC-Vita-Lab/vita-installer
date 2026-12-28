package web

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// RecentEntry deliberately has no URL, release tag, or local file name.
type RecentEntry struct {
	Name string `json:"name"`
	Repo string `json:"repo"`
}

const recentLimit = 8

var recentProject = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,37}[a-zA-Z0-9])?/[a-zA-Z0-9_.-]{1,100}$`)

func validRecent(repo string) bool {
	owner, project, _ := strings.Cut(repo, "/")
	return recentProject.MatchString(repo) && project != "." && project != ".." &&
		!strings.HasSuffix(strings.ToLower(project), ".git") &&
		!strings.EqualFold(owner, "CBOC-Vita-Lab") && !isOfficial(repo)
}

// Validate persisted data too; loading this list must never trigger a lookup.
func recentList(entries []RecentEntry, omit string) []RecentEntry {
	var out []RecentEntry
	seen := map[string]bool{strings.ToLower(omit): true}
	for _, e := range entries {
		key := strings.ToLower(e.Repo)
		if seen[key] || !validRecent(e.Repo) {
			continue
		}
		seen[key] = true
		e.Name = strings.TrimSpace(e.Name)
		if e.Name == "" || len(e.Name) > 160 || strings.ContainsAny(e.Name, "/\\?=#%@<>\r\n\x00") {
			_, e.Name, _ = strings.Cut(e.Repo, "/")
		}
		out = append(out, e)
		if len(out) == recentLimit {
			break
		}
	}
	return out
}

// Called only while constructing a new App.
func (a *App) loadRecent() {
	if a.config == "" {
		return
	}
	p := filepath.Join(a.config, "recent.json")
	if st, err := os.Lstat(p); err != nil || !st.Mode().IsRegular() || st.Size() > 32<<10 {
		return
	}
	b, err := os.ReadFile(p)
	var entries []RecentEntry
	if err == nil && json.Unmarshal(b, &entries) == nil {
		a.st.Recent = recentList(entries, "")
	}
}

// Call only after a successful public GitHub release lookup and load.
func (a *App) rememberRepo(repo, name string) {
	if validRecent(repo) {
		// Bookkeeping is optional; a write failure must not fail the download.
		_ = a.changeRecent(RecentEntry{Name: name, Repo: repo}, "")
	}
}

func (a *App) forgetRepo(repo string) error {
	if !validRecent(repo) {
		return errors.New("choose a recent GitHub project to remove")
	}
	return a.changeRecent(RecentEntry{}, repo)
}

func (a *App) changeRecent(add RecentEntry, omit string) error {
	// Serialize updates to the file without blocking progress events on disk I/O.
	a.recentMu.Lock()
	defer a.recentMu.Unlock()
	var entries []RecentEntry
	if add.Repo != "" {
		entries = append(entries, add)
	}
	a.mu.Lock()
	entries = append(entries, a.st.Recent...)
	a.mu.Unlock()
	next := recentList(entries, omit)
	if omit != "" && len(next) == len(entries) {
		return nil
	}
	if a.config == "" {
		return errors.New("recent projects need a settings folder")
	}
	path := filepath.Join(a.config, "recent.json")
	f, err := os.CreateTemp(a.config, ".recent-*")
	if err != nil {
		return errors.New("could not save recent projects")
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(next)
	if closeErr := f.Close(); err != nil || closeErr != nil || os.Rename(f.Name(), path) != nil {
		return errors.New("could not save recent projects")
	}
	a.update(func(s *State) { s.Recent = next })
	return nil
}
