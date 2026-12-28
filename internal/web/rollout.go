package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

// Keep upcoming releases out of the shared catalog read by older installers.
// The newer installer can discover them without showing a dead Get button.
var rollout = []struct {
	CatalogEntry
	vpk string
}{
	{CatalogEntry{"Mario Party 4", "CBOC-Vita-Lab/mario-party-4-vita", "GameCube party game for one to four players.", "Your own USA disc (GMPE01) or an extracted folder"}, "Mario-Party-4-Vita.vpk"},
	{CatalogEntry{"Mario Party 5", "CBOC-Vita-Lab/mario-party-5-vita", "GameCube party game for one to four players.", "Your own USA disc (GP5E01) or an extracted folder"}, "Mario-Party-5-Vita.vpk"},
	{CatalogEntry{"3 on 3 NHL Arcade", "CBOC-Vita-Lab/nhl3on3-vita", "Arcade hockey. Your Vita prepares the game on first launch.", "Your own Xbox 360 Arcade base package (58410975) or an original extraction"}, "NHL3on3-Vita.vpk"},
}

func (a *App) discover(ctx context.Context, api string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	a.mu.Lock()
	seen := map[string]bool{}
	for _, c := range a.st.Catalog {
		seen[strings.ToLower(c.Repo)] = true
	}
	a.mu.Unlock()
	// Issue the small metadata requests together so one slow repo cannot
	// delay another. Only add entries after checking the public assets.
	type result struct {
		i     int
		ready bool
	}
	results := make(chan result, len(rollout))
	requested := 0
	for i, g := range rollout {
		if seen[strings.ToLower(g.Repo)] {
			continue
		}
		requested++
		go func(i int) {
			g := rollout[i]
			ready := false
			if rel, err := lookupRelease(ctx, api+g.Repo+"/releases/latest", g.Repo, ""); err == nil && rel.Tag != "" && !rel.Draft && !rel.Prerelease {
				found := map[string]bool{}
				for _, entry := range rel.Assets {
					if (entry.Size > 0 || entry.Digest != "") && entry.URL == "https://github.com/"+g.Repo+"/releases/download/"+rel.Tag+"/"+entry.Name {
						found[entry.Name] = true
					}
				}
				ready = found[g.vpk] && found["cboc-release.json"]
			}
			results <- result{i, ready}
		}(i)
	}
	available := make([]bool, len(rollout))
	for i := 0; i < requested; i++ {
		r := <-results
		available[r.i] = r.ready
	}
	a.update(func(s *State) {
		for _, c := range s.Catalog {
			seen[strings.ToLower(c.Repo)] = true
		}
		for i, g := range rollout {
			if available[i] && !seen[strings.ToLower(g.Repo)] {
				s.Catalog = append(s.Catalog, g.CatalogEntry)
			}
		}
	})
}

// These ports need only the VPK and the schema-1 description. Downloading
// thousands of source files is unnecessary when both digests are published.
func compactApp(repo string, metadata asset, body []byte, apps []asset) *asset {
	if metadata.Name != "cboc-release.json" {
		return nil
	}
	hash := sha256.Sum256(body)
	if metadata.Digest != "sha256:"+hex.EncodeToString(hash[:]) {
		return nil
	}
	m, err := release.ParseManifest(body)
	if err != nil || m.Build != nil || len(m.Copy) != 0 || m.Held != "" || len(m.VPKSHA256) != 64 {
		return nil
	}
	if map[string]string{
		"CBOC-Vita-Lab/melee-hd":           "MLHD00001",
		"CBOC-Vita-Lab/mario-party-4-vita": "MP4V00001",
		"CBOC-Vita-Lab/mario-party-5-vita": "MP5V00001",
		"CBOC-Vita-Lab/nhl3on3-vita":       "NHL300001",
	}[repo] != m.TitleID || m.TitleID == "" {
		return nil
	}
	for _, n := range m.Needs {
		if len(n.Prepare) > 0 {
			return nil
		}
	}
	for i, as := range apps {
		if as.Name == m.VPK && as.Digest == "sha256:"+m.VPKSHA256 {
			return &apps[i]
		}
	}
	return nil
}
