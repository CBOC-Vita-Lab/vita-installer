package web

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type publicTransport func(*http.Request) (*http.Response, error)

func TestThirdPartyReleaseLinks(t *testing.T) {
	const base = "https://github.com/other/collection/releases/"
	for _, link := range []string{"download/v1.0/port.vpk", "latest/download/port.zip"} {
		if releasePage(base+link) != nil {
			t.Fatal("direct asset became a repository lookup")
		}
	}
	if m := releasePage(base + "tag/v1.0"); m == nil || m[3] != "v1.0" {
		t.Fatal("tag not preserved")
	}
	if m := releasePage(base + "latest"); m == nil || m[1] != "other" || m[2] != "collection" {
		t.Fatal("missing repository")
	}
}

func (f publicTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPublicDownloadsWhenRateLimited(t *testing.T) {
	sum := strings.Repeat("a", 64)
	sums := sum + "  cboc-release.json\n" + sum + "  NHL3on3-Vita.vpk\n" + sum + "  docs/test.json\n"
	const repo = "CBOC-Vita-Lab/nhl3on3-vita"
	const base = "https://github.com/" + repo + "/releases/"
	const api = "https://api.github.com/repos/" + repo + "/releases/latest"
	old := httpClient
	failures := 0
	defer func() { httpClient = old }()
	httpClient = &http.Client{Transport: publicTransport(func(r *http.Request) (*http.Response, error) {
		h := make(http.Header)
		code, body := 200, ""
		switch r.URL.String() {
		case "https://api.github.com/repos/other/missing/releases/latest":
			code = 404
			failures++
		case api:
			code = 403
			h.Set("X-RateLimit-Remaining", "0")
		case base + "latest":
			if r.Method != http.MethodHead {
				t.Error("expected HEAD")
			}
			code = 302
			h.Set("Location", base+"tag/v1.0")
		case base + "tag/v1.0":
		case base + "download/v1.0/SHA256SUMS":
			body = sums
		case "https://github.com/" + Repo + "/releases/download/v2.3/SHA256SUMS.txt":
			body = sum + "  CBOC-Vita-Installer-2.3-mac.zip\n"
		case "https://github.com/CBOC-Vita-Lab/infected-vita/releases/download/v2.1.1/SHA256SUMS":
			body = sum + "  vita-install.json\n" + sum + "  infected-aot-v2.1.1.vpk\n"
		default:
			t.Errorf("unexpected request %s", r.URL)
			code = 404
		}
		return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	ctx := context.Background()
	app := NewApp("2.3.1", t.TempDir(), t.TempDir())
	for i := 0; i < 2; i++ {
		app.latest(ctx, "other/missing")
	}
	if failures != 1 {
		t.Fatal("repeated a failed lookup immediately")
	}
	rel, err := lookupRelease(ctx, api, repo, "")
	if err != nil || rel.Tag != "v1.0" || len(rel.Assets) != 2 || rel.Assets[1].URL != base+"download/v1.0/NHL3on3-Vita.vpk" || rel.Assets[1].Digest != "sha256:"+sum {
		t.Fatalf("%+v %v", rel, err)
	}
	if _, err := publicRelease(ctx, "other/repo", "v1.0"); err == nil {
		t.Fatal("third party fallback")
	}
	if _, err := publicRelease(ctx, repo, "../latest"); err == nil {
		t.Fatal("accepted invalid tag")
	}
	r, err := publicRelease(ctx, Repo, "v2.3")
	if err != nil || len(r.Assets) != 1 || r.Assets[0].Digest != "sha256:"+sum {
		t.Fatalf("installer: %+v %v", r, err)
	}
	r, err = publicRelease(ctx, "CBOC-Vita-Lab/infected-vita", "v2.1.1")
	if err != nil || len(r.Assets) != 1 || r.Assets[0].Name != "vita-install.json" {
		t.Fatalf("builder: %+v %v", r, err)
	}
	for _, s := range []string{"", "not-a-hash  cboc-release.json", sums + sums, sum + "  NHL3on3-Vita.vpk", sum + "  cboc-release.json"} {
		sums = s
		if _, err := publicRelease(ctx, repo, "v1.0"); err == nil {
			t.Fatal("accepted invalid or duplicate checksum")
		}
	}
}
