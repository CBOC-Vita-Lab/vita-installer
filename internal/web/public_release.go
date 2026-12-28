package web

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// Networks shared by many players can exhaust GitHub's anonymous API
// allowance. The ordinary public release downloads still work. Limit
// this route to our own named releases with published checksum lists.
var errRateLimit = errors.New("GitHub's release API is temporarily rate limited")
var releaseVersion = regexp.MustCompile(`^v[0-9]+(\.[0-9]+){1,3}$`)

func isOfficial(repo string) bool {
	if repo == Repo {
		return true
	}
	for _, g := range builtinCatalog() {
		if g.Repo == repo {
			return true
		}
	}
	for _, g := range rollout {
		if g.Repo == repo {
			return true
		}
	}
	return false
}

func publicTag(ctx context.Context, repo string) (string, error) {
	if !isOfficial(repo) {
		return "", errRateLimit
	}
	base := "https://github.com/" + repo + "/releases/"
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, base+"latest", nil)
	if err != nil {
		return "", err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	tag := strings.TrimPrefix(resp.Request.URL.String(), base+"tag/")
	if resp.StatusCode != 200 || !releaseVersion.MatchString(tag) {
		return "", fmt.Errorf("no published version of %s found", repo)
	}
	return tag, nil
}

// Pin the checksums and each asset to the same tag even when a release
// changes mid-download. Never guess an asset URL without a checksum.
func publicRelease(ctx context.Context, repo, tag string) (ghRelease, error) {
	var rel ghRelease
	if !isOfficial(repo) {
		return rel, errRateLimit
	}
	if tag == "" {
		var err error
		if tag, err = publicTag(ctx, repo); err != nil {
			return rel, err
		}
	}
	if !releaseVersion.MatchString(tag) {
		return rel, errRateLimit
	}
	base := "https://github.com/" + repo + "/releases/"
	prefix := base + "download/" + tag + "/"
	filename := "SHA256SUMS"
	if repo == Repo || repo == "CBOC-Vita-Lab/strikers-charged-vita" {
		filename += ".txt"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, prefix+filename, nil)
	if err != nil {
		return rel, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return rel, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return rel, errors.New("could not download the published checksums")
	}
	rel.Tag = tag
	rel.HTML = base + "tag/" + tag
	b, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(b) > 4<<20 {
		return ghRelease{}, errors.New("incomplete or oversized checksum list")
	}
	scan := bufio.NewScanner(strings.NewReader(string(b)))
	seen := map[string]bool{}
	for scan.Scan() {
		fields := strings.Fields(scan.Text())
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name == "" || strings.ContainsAny(name, "/\\?#%:") || strings.HasPrefix(name, ".") {
			continue
		}
		if repo == Repo {
			if !strings.HasPrefix(name, "CBOC-Vita-Installer-"+strings.TrimPrefix(tag, "v")+"-") {
				continue
			}
		} else if repo == "CBOC-Vita-Lab/infected-vita" {
			if name != "vita-install.json" {
				continue
			}
		} else if name != "cboc-release.json" && !strings.HasSuffix(name, ".vpk") {
			continue
		}
		digest, err := hex.DecodeString(fields[0])
		if err != nil || len(digest) != 32 || seen[name] {
			return ghRelease{}, errors.New("invalid or duplicate release checksum")
		}
		seen[name] = true
		rel.Assets = append(rel.Assets, asset{Name: name, URL: prefix + name, Digest: "sha256:" + strings.ToLower(fields[0])})
	}
	if scan.Err() != nil || len(rel.Assets) == 0 {
		return ghRelease{}, errors.New("no usable downloads in the published checksums")
	}
	if repo != Repo && repo != "CBOC-Vita-Lab/infected-vita" && (!seen["cboc-release.json"] || len(rel.Assets) != 2) {
		return ghRelease{}, errors.New("the published checksums do not identify one app and its setup file. Open the complete install ZIP instead")
	}
	return rel, nil
}

func lookupRelease(ctx context.Context, api, repo, tag string) (ghRelease, error) {
	var rel ghRelease
	err := getJSON(ctx, api, &rel)
	if errors.Is(err, errRateLimit) {
		if !isOfficial(repo) {
			return ghRelease{}, errors.New("GitHub is limiting release searches. Paste the direct VPK or ZIP download link, or open a local file")
		}
		return publicRelease(ctx, repo, tag)
	}
	return rel, err
}
