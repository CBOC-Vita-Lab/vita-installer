// Package web runs the installer's local web interface and holds its state.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/device"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/ftp"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/install"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
	"github.com/CBOC-Vita-Lab/vita-installer/internal/selfupdate"
)

// Item is a release in the install list.
type Item struct {
	*release.Release
	Installed bool            `json:"installed"`        // already on the Vita (this install updates it)
	Same      bool            `json:"same"`             // this exact release is what is installed
	OnVita    string          `json:"onVita,omitempty"` // the installed release's tag or version, if known
	Status    string          `json:"status"`           // ready, needs, queued, working, done, failed
	Error     string          `json:"error,omitempty"`
	Result    *install.Result `json:"result,omitempty"`
	Launched  bool            `json:"launched,omitempty"`
	Art       *ArtInfo        `json:"art,omitempty"`
	GameData  *GameData       `json:"gameData,omitempty"`
}

// Job is the running installation.
type Job struct {
	ItemID   string           `json:"itemId"`
	Name     string           `json:"name"`
	Progress install.Progress `json:"progress"`
	Index    int              `json:"index"`
	Count    int              `json:"count"`
}

// Task is a slower action such as a download, shown with progress.
type Task struct {
	Text  string `json:"text"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// State is everything the page shows.
type State struct {
	Recent    []RecentEntry  `json:"recent"`
	Version   string         `json:"version"`
	OS        string         `json:"os"`
	Vitas     []device.Vita  `json:"vitas"`
	Vita      *device.Vita   `json:"vita"`
	Drives    []device.Drive `json:"drives"`
	Drive     string         `json:"drive"`
	Scanning  bool           `json:"scanning"`
	Scanned   bool           `json:"scanned"`
	Items     []*Item        `json:"items"`
	Job       *Job           `json:"job"`
	Task      *Task          `json:"task"`
	Notice    string         `json:"notice"`
	NoticeBad bool           `json:"noticeBad"`
	Update    *Update        `json:"update"`
	Catalog   []CatalogEntry `json:"catalog"`
	Library   []LibraryGame  `json:"library"`   // games this installer put on the connected Vita
	SteamGrid bool           `json:"steamGrid"` // a SteamGridDB API key is set
	ArtAuto   bool           `json:"artAuto"`   // artwork is refreshed when a Vita connects
	Dialogs   bool           `json:"dialogs"`
	Shader    *ShaderState   `json:"shader"` // the shader compiler on the connected Vita, if known
	Seq       int64          `json:"seq"`
}

// App owns the state. All methods are safe for concurrent use.
type App struct {
	recentMu  sync.Mutex
	pending   *releaseChoices // protected by the load reservation
	bg        sync.WaitGroup  // background refreshes (tests wait for them)
	mu        sync.Mutex
	st        State
	cache     string
	config    string
	changed   chan struct{}
	subs      map[chan struct{}]bool
	cancelJob context.CancelFunc
	loading   bool   // covers a whole Add or AddURL, including gaps between progress updates
	refreshID uint64 // invalidates in-flight checks when a job or newer refresh starts
	scanMu    sync.Mutex
	lastHost  string
	tags      map[string]latestTag
	staged    *selfupdate.Staged
	sgdbKey   string
	artMu     sync.Mutex // one artwork refresh at a time
}

// NewApp prepares state, loading saved settings.
func NewApp(version, cache, config string) *App {
	a := &App{cache: cache, config: config, subs: map[chan struct{}]bool{}}
	a.st.Version = version
	a.st.Dialogs = true
	a.st.ArtAuto = true
	a.st.Catalog = builtinCatalog()
	os.MkdirAll(cache, 0o755)
	os.MkdirAll(config, 0o755)
	a.loadRecent()
	var saved settingsFile
	if b, err := os.ReadFile(filepath.Join(config, "settings.json")); err == nil {
		json.Unmarshal(b, &saved)
	}
	a.lastHost = saved.LastHost
	a.sgdbKey = saved.SteamGridKey
	a.st.SteamGrid = a.sgdbKey != ""
	a.st.ArtAuto = !saved.NoArtRefresh
	go cleanOld(cache, 48*time.Hour)
	return a
}

// cleanOld removes copies of dragged files, downloads, unpacked releases, prepared games and
// interrupted work left from earlier sessions, so the cache does not grow.
func cleanOld(cache string, age time.Duration) {
	for _, sub := range []string{"uploads", "downloads", "releases", "prepared", "tools", filepath.Join("work", "apps"), filepath.Join("work", "discs")} {
		entries, _ := os.ReadDir(filepath.Join(cache, sub))
		for _, e := range entries {
			info, err := e.Info()
			if err == nil && time.Since(info.ModTime()) > age {
				os.RemoveAll(filepath.Join(cache, sub, e.Name()))
			}
		}
	}
}

// settingsFile is what is kept between runs.
type settingsFile struct {
	LastHost, SteamGridKey string
	NoArtRefresh           bool `json:",omitempty"` // "Refresh artwork automatically" is on unless this says otherwise
}

func (a *App) saveSettings() {
	a.mu.Lock()
	b, _ := json.Marshal(settingsFile{a.lastHost, a.sgdbKey, !a.st.ArtAuto})
	a.mu.Unlock()
	os.WriteFile(filepath.Join(a.config, "settings.json"), b, 0o600) // holds the player's API key
}

// Snapshot returns the state as JSON.
func (a *App) Snapshot() []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, _ := json.Marshal(&a.st)
	return b
}

// update changes state under the lock and notifies the page.
func (a *App) update(fn func(s *State)) {
	a.mu.Lock()
	v, drive := a.st.Vita, a.st.Drive
	fn(&a.st)
	// Never reuse "already on your Vita" from a different device, even
	// if its replacement is still being checked or can't be reached.
	if v != a.st.Vita || drive != a.st.Drive {
		a.refreshID++
		a.st.Library, a.st.Shader = nil, nil
		newTarget := a.st.Drive != "" && a.st.Drive != drive ||
			a.st.Vita != nil && (v == nil || a.st.Vita.Host != v.Host || a.st.Vita.Port != v.Port)
		for _, it := range a.st.Items {
			it.Installed, it.Same, it.OnVita = false, false, ""
			// Keep manual USB instructions visible after ejecting the drive,
			// but never show them as a successful install on another target.
			if newTarget && it.Status == "done" {
				it.Status, it.Result, it.Launched = "", nil, false
			}
			for _, in := range it.Inputs {
				if in.State == "skip" {
					in.State, in.Message = "", ""
				}
			}
			setStatus(it)
		}
	}
	a.notifyLocked()
	a.mu.Unlock()
}

func (a *App) notifyLocked() {
	a.st.Seq++
	for c := range a.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// Subscribe returns a channel that receives a signal on each change.
func (a *App) Subscribe() (chan struct{}, func()) {
	c := make(chan struct{}, 1)
	a.mu.Lock()
	a.subs[c] = true
	a.mu.Unlock()
	return c, func() {
		a.mu.Lock()
		delete(a.subs, c)
		a.mu.Unlock()
	}
}

// Busy reports whether an install is running (the app should not quit).
func (a *App) Busy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.loading || a.st.Job != nil || a.st.Task != nil
}

func (a *App) notice(msg string, bad bool) {
	a.update(func(s *State) { s.Notice, s.NoticeBad = msg, bad })
}

// ---- Finding the Vita ----

// Watch keeps looking for the Vita until ctx ends.
func (a *App) Watch(ctx context.Context) {
	for {
		a.Scan(ctx)
		wait := 4 * time.Second
		a.mu.Lock()
		connected := a.st.Vita != nil || a.st.Drive != ""
		a.mu.Unlock()
		if connected {
			wait = 6 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Scan refreshes drives and network Vitas once.
func (a *App) Scan(ctx context.Context) {
	if !a.scanMu.TryLock() {
		return
	}
	defer a.scanMu.Unlock()
	if a.Busy() {
		return
	}
	drives := device.Drives()
	a.mu.Lock()
	current, driveBefore, preferredHost := a.st.Vita, a.st.Drive, a.lastHost
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		changed := a.st.Drive != driveBefore || a.st.Vita != current
		a.mu.Unlock()
		if changed {
			a.refreshItems()
		}
	}()
	// A connected Vita only needs a quick check that it is still there.
	if current != nil {
		if alive(current.Host, current.Port) {
			a.update(func(s *State) { s.Drives = drives; a.pickDrive(s) })
			return
		}
	}
	a.update(func(s *State) { s.Scanning = true; s.Drives = drives; a.pickDrive(s) })
	var preferred []string
	if preferredHost != "" {
		preferred = append(preferred, preferredHost)
	}
	vitas := device.Scan(ctx, preferred)
	var changedVita *device.Vita
	a.update(func(s *State) {
		s.Scanning, s.Scanned = false, true
		if s.Vita != current || s.Job != nil {
			return // a manual selection or installation overtook the scan
		}
		s.Vitas = vitas
		if s.Vita != nil {
			still := false
			for _, v := range vitas {
				if v.Host == s.Vita.Host {
					still = true
				}
			}
			if !still {
				s.Vita = nil
			}
		}
		if s.Vita == nil && len(vitas) > 0 && s.Drive == "" {
			pick := vitas[0]
			for _, v := range vitas {
				if v.Host == a.lastHost {
					pick = v
				}
			}
			s.Vita = &pick
			a.lastHost = pick.Host
			changedVita = &pick
		}
	})
	if changedVita != nil {
		a.saveSettings()
	}
}

func (a *App) pickDrive(s *State) {
	if s.Job != nil {
		return
	}
	if s.Drive != "" {
		for _, d := range s.Drives {
			if d.Path == s.Drive {
				return
			}
		}
		s.Drive = ""
	}
	if s.Vita == nil && len(s.Drives) == 1 {
		s.Drive = s.Drives[0].Path
	}
}

func alive(host string, port int) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprint(port)), 2*time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// Connect selects a Vita by address (typed by the player) or a drive path.
func (a *App) Connect(ctx context.Context, host, drive string) error {
	selectTarget := func(fn func(*State)) error {
		var err error
		a.update(func(s *State) {
			if s.Job != nil {
				err = errors.New("wait until the installation finishes")
				return
			}
			fn(s)
		})
		return err
	}
	if drive != "" {
		if !device.LooksLikeVita(drive) {
			return errors.New("that folder is not a Vita memory card (it has no app and data folders)")
		}
		if err := selectTarget(func(s *State) { s.Drive, s.Vita = drive, nil }); err != nil {
			return err
		}
		a.refreshItems()
		return nil
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return selectTarget(func(s *State) { s.Vita, s.Drive = nil, "" })
	}
	port := device.FTPPort
	if h, p, err := net.SplitHostPort(host); err == nil {
		host = h
		fmt.Sscan(p, &port)
	}
	v, err := device.Probe(ctx, host, port)
	if err != nil {
		return fmt.Errorf("no Vita answered at %s. On the Vita, open VitaShell and press SELECT, then try again", host)
	}
	if err := selectTarget(func(s *State) {
		a.lastHost = host
		s.Vita, s.Drive = v, ""
		found := false
		for _, x := range s.Vitas {
			if x.Host == v.Host {
				found = true
			}
		}
		if !found {
			s.Vitas = append(s.Vitas, *v)
		}
	}); err != nil {
		return err
	}
	a.saveSettings()
	a.refreshItems()
	return nil
}

// refreshItems re-checks each release against the connected Vita.
func (a *App) refreshItems() {
	a.mu.Lock()
	if a.st.Job != nil {
		a.mu.Unlock()
		return
	}
	a.refreshID++
	id := a.refreshID
	v, drive := a.st.Vita, a.st.Drive
	items := append([]*Item(nil), a.st.Items...)
	// Check works on copies taken under the lock: the player may be choosing
	// an input (which changes it) while the Vita is being looked at.
	rels := make([]*release.Release, len(items))
	for i, it := range items {
		rels[i] = snapshot(it.Release)
	}
	a.mu.Unlock()
	a.background(a.refreshLibrary)
	a.background(func() { a.refreshShader(context.Background()) })
	for i, it := range items {
		p, err := install.Check(context.Background(), v, drive, rels[i])
		if err != nil {
			continue
		}
		a.update(func(s *State) {
			if id != a.refreshID || s.Vita != v || s.Drive != drive || s.Job != nil ||
				it.Status == "working" || it.Status == "queued" || a.findItem(it.ID) != it {
				return
			}
			it.Installed = p.Installed
			it.Same = p.Same
			it.OnVita = ""
			if p.Receipt != nil {
				it.OnVita = p.Receipt.Release
			}
			for _, in := range it.Inputs {
				have := p.Inputs[in.ID]
				switch {
				case it.Build != nil && it.Build.From == in.ID:
					// The disc a game is built from is needed on this computer
					// every time, even when a copy is already on the Vita.
					if in.State == "skip" {
						in.State, in.Message = "", ""
					}
				case have && in.Path == "":
					// Already on the Vita: nothing to choose, nothing to send.
					in.State, in.Message = "skip", "Already on your Vita."
				case !have && in.State == "skip":
					in.State, in.Message = "", ""
				}
			}
			setStatus(it)
		})
	}
}

func setStatus(it *Item) {
	if it.Status == "working" || it.Status == "queued" {
		return
	}
	if it.Status == "done" || (it.Status == "failed" && it.Error != "") {
		return // keep the reason a failed install shows until the player acts
	}
	it.Status = "ready"
	if it.Held != "" {
		it.Status = "held"
		return
	}
	if it.Release.Unmet() != nil {
		it.Status = "needs"
	}
}

// ---- Adding releases ----

func (a *App) beginLoad() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loading || a.st.Job != nil || a.st.Task != nil {
		return errors.New("wait until the current job is finished")
	}
	a.loading = true
	return nil
}

func (a *App) endLoad() {
	a.mu.Lock()
	a.loading = false
	a.mu.Unlock()
}

// Add loads a release from a local path.
func (a *App) Add(path string) error {
	if err := a.beginLoad(); err != nil {
		return err
	}
	defer a.endLoad()
	return a.addFrom(path, "", "")
}

// addFrom loads a local release or a download already reserved by AddURL.
func (a *App) addFrom(path, repo, tag string) error {
	a.update(func(s *State) { s.Task = &Task{Text: "Opening " + filepath.Base(path)} })
	defer a.update(func(s *State) { s.Task = nil })
	rs, err := release.Load(path, a.cache)
	if err != nil {
		return err
	}
	var added []*Item
	for _, r := range rs {
		r.Repo, r.Tag = repo, tag
		install.AutoFind(r)
		it := &Item{Release: r}
		a.applyArt(it) // the artwork chosen for this game before, if any
		added = append(added, it)
	}
	a.update(func(s *State) {
		for _, it := range added {
			replaced := false
			for i, old := range s.Items {
				if old.TitleID == it.TitleID {
					s.Items[i] = it
					replaced = true
				}
			}
			if !replaced {
				s.Items = append(s.Items, it)
			}
			setStatus(it)
		}
		s.Notice = ""
	})
	a.background(a.refreshItems)
	return nil
}

// Remove drops a release from the list.
func (a *App) Remove(id string) {
	a.update(func(s *State) {
		for i, it := range s.Items {
			if it.ID == id && it.Status != "working" && it.Status != "queued" {
				s.Items = append(s.Items[:i], s.Items[i+1:]...)
				return
			}
		}
	})
}

// SetInput records the file chosen for one of a release's needs.
func (a *App) SetInput(itemID, inputID, path string) error {
	return a.setInput(itemID, inputID, path, false)
}

func (a *App) setInput(itemID, inputID, path string, requireValid bool) error {
	var target *release.Input
	var probe release.Input
	a.mu.Lock()
	it := a.findItem(itemID)
	if it != nil {
		for _, in := range it.Inputs {
			if in.ID == inputID {
				target = in
				probe = *in
				break
			}
		}
	}
	a.mu.Unlock()
	if target == nil {
		return errors.New("that item is no longer in the list")
	}
	install.CheckInput(&probe, path)
	// A rejected drag-and-drop copy is temporary. Don't replace a previous
	// selection or publish a path the caller is about to remove.
	if requireValid && probe.State != "ok" {
		if probe.Message == "" {
			return errors.New("this input does not accept folders")
		}
		return errors.New(probe.Message)
	}
	var err error
	a.update(func(s *State) {
		if a.findItem(itemID) != it {
			err = errors.New("that item is no longer in the list")
			return
		}
		if it.Status == "working" || it.Status == "queued" {
			err = errors.New("wait until the installation finishes")
			return
		}
		*target = probe
		if it.Status == "done" || it.Status == "failed" {
			it.Status = ""
		}
		setStatus(it)
	})
	return err
}

// ---- Installing ----

// Reserve the job and its cancel handle under the same lock as the
// eligibility check. The worker itself must run outside the lock.
func (a *App) startJobLocked(job *Job) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	a.refreshID++
	a.cancelJob = cancel
	a.st.Job, a.st.Notice = job, ""
	a.notifyLocked()
	return ctx, cancel
}

// Install runs every ready release in order.
func (a *App) Install(onlyID string) error {
	a.mu.Lock()
	if a.loading || a.st.Job != nil || a.st.Task != nil {
		a.mu.Unlock()
		return errors.New("wait until the current job is finished")
	}
	v, drive := a.st.Vita, a.st.Drive
	if v == nil && drive == "" {
		a.mu.Unlock()
		return errors.New("connect your Vita first")
	}
	type queued struct {
		item *Item
		rel  *release.Release
	}
	var queue []queued
	for _, it := range a.st.Items {
		if (onlyID == "" || it.ID == onlyID) && (it.Status == "ready" || it.Status == "failed" || (onlyID != "" && it.Status == "done")) {
			rel := snapshot(it.Release)
			if it.GameData != nil && rel.ManualData {
				rel.ExtraRoot = it.GameData.root
				rel.ExtraData = append([]release.Bundled(nil), it.GameData.inventory...)
			}
			queue = append(queue, queued{it, rel})
			it.Status, it.Error, it.Result = "queued", "", nil
		}
	}
	if len(queue) == 0 {
		a.mu.Unlock()
		return errors.New("nothing is ready to install yet")
	}
	ctx, cancel := a.startJobLocked(&Job{Count: len(queue)})
	a.mu.Unlock()
	a.background(func() {
		defer cancel()
		for i, next := range queue {
			it := next.item
			a.update(func(s *State) {
				it.Status = "working"
				s.Job = &Job{ItemID: it.ID, Name: it.Name, Index: i, Count: len(queue), Progress: install.Progress{Phase: "prepare", Text: "Starting", ETA: -1}}
			})
			var last time.Time
			var checked *GameData
			var err error
			if next.rel.ExtraRoot != "" {
				checked, err = checkDataSelection(next.rel)
			}
			var res *install.Result
			if err == nil {
				res, err = install.Run(ctx, next.rel, install.Options{
					Vita: v, Drive: drive, Cache: filepath.Join(a.cache, "work"),
					OnProgress: func(p install.Progress) {
						if p.Phase == "send" && time.Since(last) < 200*time.Millisecond {
							return
						}
						last = time.Now()
						a.update(func(s *State) {
							if s.Job != nil {
								s.Job.Progress = p
							}
						})
					},
				})
			}
			a.update(func(s *State) {
				if checked != nil {
					it.GameData = checked
				}
				if err != nil {
					it.Status = "failed"
					if ctx.Err() != nil {
						it.Error = "Stopped. Press Install to continue where it left off."
					} else {
						it.Error = friendly(err)
					}
				} else {
					it.Status, it.Result = "done", res
					it.Installed = res.Installed || it.Installed
					if res.Built != nil {
						// Now the app is known: its icon and artwork can be shown.
						it.Release.VPK, it.Release.App = res.Built.Path, res.Built
						a.applyArt(it)
					}
				}
			})
			if ctx.Err() != nil {
				for _, rest := range queue[i+1:] {
					a.update(func(s *State) { rest.item.Status = ""; setStatus(rest.item) })
				}
				break
			}
		}
		a.update(func(s *State) { s.Job, a.cancelJob = nil, nil })
		a.refreshItems()
	})
	return nil
}

// Cancel stops the running installation.
func (a *App) Cancel() {
	a.mu.Lock()
	cancel := a.cancelJob
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Launch starts an installed app on the Vita.
func (a *App) Launch(id string) error {
	a.mu.Lock()
	v := a.st.Vita
	var title string
	for _, it := range a.st.Items {
		if it.ID == id {
			title = it.TitleID
		}
	}
	a.mu.Unlock()
	if v == nil || !v.Companion {
		return errors.New("launching needs Vita Companion on the Vita")
	}
	if err := install.Launch(context.Background(), v, title); err != nil {
		return fmt.Errorf("the Vita could not start the app: %v", err)
	}
	a.update(func(s *State) {
		for _, it := range s.Items {
			if it.ID == id {
				it.Launched = true
			}
		}
	})
	return nil
}

func friendly(err error) string {
	msg := err.Error()
	low := strings.ToLower(msg)
	var fe *ftp.Error
	if errors.As(err, &fe) {
		switch fe.Code {
		case 452, 552:
			return "Your Vita's memory card is full. Free up space on it (or choose a smaller HD pack), then press Install again. Finished files are not sent twice."
		case 426, 451:
			return "Your Vita stopped receiving a file. This usually means its memory card is full or the Vita went to sleep. Check its free space in VitaShell (Select on ux0:), keep it awake, then press Install again."
		}
	}
	switch {
	case strings.Contains(low, "connection refused"), strings.Contains(low, "i/o timeout"), strings.Contains(low, "connection reset"),
		strings.Contains(low, "broken pipe"), strings.Contains(low, "no route"), strings.Contains(low, "eof"):
		return "Lost the connection to the Vita. Keep it awake with VitaShell open, then press Install again. Finished files are not sent twice."
	}
	if msg != "" {
		msg = strings.ToUpper(msg[:1]) + msg[1:]
		if !strings.HasSuffix(msg, ".") {
			msg += "."
		}
	}
	return msg
}

// snapshot copies a release and its inputs, so it can be read without the
// lock while the original keeps changing.
func snapshot(r *release.Release) *release.Release {
	if r == nil {
		return nil
	}
	c := *r
	c.Inputs = make([]*release.Input, len(r.Inputs))
	for i, in := range r.Inputs {
		x := *in
		c.Inputs[i] = &x
	}
	return &c
}

// background runs f on its own goroutine, counted in a.bg.
func (a *App) background(f func()) {
	a.bg.Add(1)
	go func() {
		defer a.bg.Done()
		f()
	}()
}
