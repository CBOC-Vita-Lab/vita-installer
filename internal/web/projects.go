package web

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

var shortRepo = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_.-]+$`)

func normalizeLink(raw string) string {
	raw = strings.TrimSpace(raw)
	if shortRepo.MatchString(raw) && !strings.Contains(strings.SplitN(raw, "/", 2)[0], ".") {
		return "https://github.com/" + raw
	}
	if strings.HasPrefix(raw, "github.com/") || strings.HasPrefix(raw, "www.github.com/") {
		return "https://" + raw
	}
	return raw
}

type releaseChoices struct {
	repo    string
	rel     ghRelease
	options []asset
}

func (a *App) openProject(ctx context.Context, repo string, rel ghRelease) (map[string]interface{}, error) {
	if !isOfficial(repo) {
		var options []asset
		for _, as := range rel.Assets {
			n := strings.ToLower(as.Name)
			if kitName.MatchString(n) || strings.Contains(n, "sha256") || strings.Contains(n, "checksum") {
				continue
			}
			if strings.HasSuffix(n, ".vpk") || strings.HasSuffix(n, ".zip") && !strings.Contains(n, "source") && !strings.Contains(n, "-src.") {
				options = append(options, as)
			}
		}
		if len(options) > 1 {
			sort.SliceStable(options, func(i, j int) bool {
				return strings.EqualFold(filepath.Ext(options[i].Name), ".vpk") && !strings.EqualFold(filepath.Ext(options[j].Name), ".vpk")
			})
			a.pending = &releaseChoices{repo, rel, options}
			return map[string]interface{}{"repo": repo, "tag": rel.Tag, "choices": options}, nil
		}
	}
	return nil, a.getProject(ctx, repo, rel)
}

func (a *App) chooseRelease(ctx context.Context, repo, tag, name string) error {
	if err := a.beginLoad(); err != nil {
		return err
	}
	defer a.endLoad()
	p := a.pending
	if p != nil && p.repo == repo && p.rel.Tag == tag {
		for _, option := range p.options {
			if option.Name != name {
				continue
			}
			assets := []asset{option}
			if strings.EqualFold(filepath.Ext(name), ".vpk") {
				// Keep the checks and extra inputs of a matching sidecar.
				for _, meta := range p.rel.Assets {
					if !strings.EqualFold(filepath.Ext(meta.Name), ".json") || meta.Size >= 1<<20 {
						continue
					}
					b := a.readSmall(ctx, meta)
					if len(b) == 0 {
						return errors.New("could not check the release metadata. Please try again")
					}
					if strings.EqualFold(meta.Name, release.ManifestName) || strings.EqualFold(meta.Name, "cboc-release.json") {
						if _, err := release.ParseManifest(b); err != nil {
							return err
						}
					}
					target, sum, _ := release.AppOf(b)
					if strings.EqualFold(target, name) || sum != "" && strings.EqualFold("sha256:"+sum, option.Digest) {
						if sum != "" && option.Digest != "" && !strings.EqualFold("sha256:"+sum, option.Digest) {
							return errors.New("the release file and app checksums disagree")
						}
						assets = append(assets, meta)
						break
					}
				}
			}
			err := a.getProject(ctx, repo, ghRelease{Tag: tag, Assets: assets})
			if err == nil {
				a.pending = nil
			}
			return err
		}
	}
	return errors.New("the release changed. Open its GitHub link again")
}

func (a *App) getProject(ctx context.Context, repo string, rel ghRelease) error {
	if err := a.addRelease(ctx, repo, rel); err != nil {
		return err
	}
	if !isOfficial(repo) {
		a.mu.Lock()
		var name string
		for _, it := range a.st.Items {
			if it.Repo == repo && it.Tag == rel.Tag {
				name = it.Name
				break
			}
		}
		a.mu.Unlock()
		if name != "" {
			a.rememberRepo(repo, name)
		}
	}
	return nil
}
