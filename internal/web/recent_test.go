package web

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRecentProjects(t *testing.T) {
	c := t.TempDir()
	a := NewApp("test", t.TempDir(), c)
	for i := 0; i < 10; i++ {
		a.rememberRepo(fmt.Sprintf("dev-1/game%d", i), fmt.Sprintf("Game %d", i))
	}
	a.rememberRepo("DEV-1/game4", "Updated title")
	again := NewApp("test", t.TempDir(), c)
	got := again.st.Recent
	if len(got) != 8 || got[0].Name != "Updated title" || got[1].Repo != "dev-1/game9" || got[7].Repo != "dev-1/game2" {
		t.Fatalf("unexpected order: %+v", got)
	}
	if err := again.forgetRepo("dev-1/GAME4"); err != nil {
		t.Fatal(err)
	}
	if err := again.forgetRepo("dev-1/GAME4"); err != nil {
		t.Fatal(err)
	}
	got = NewApp("test", t.TempDir(), c).st.Recent
	if len(got) != 7 || got[0].Repo != "dev-1/game9" {
		t.Fatalf("forgotten project came back: %+v", got)
	}
}

func TestRecentRejectsNonProjects(t *testing.T) {
	c := t.TempDir()
	a := NewApp("test", t.TempDir(), c)
	for _, repo := range []string{
		Repo, builtinCatalog()[0].Repo, strings.ToLower(rollout[0].Repo),
		"https://example.org/org/project", "org/project?query", "org/project#frag",
		"org/project/tag", "org/..", "org/.", "org/project.git", "../repo",
		"file:///path/to/file", "org/evil\n", "C:\\Downloads\\file.vpk", "org/repo%20",
	} {
		a.rememberRepo(repo, "ignored")
	}
	if len(a.st.Recent) != 0 {
		t.Fatalf("unexpected projects: %+v", a.st.Recent)
	}
	a.rememberRepo("org/other", "https://example.org/link?private=1")
	a.rememberRepo("org/project", "/private/folder/app.vpk")
	data, err := os.ReadFile(filepath.Join(c, "recent.json"))
	if err != nil || strings.Contains(string(data), "private") || len(a.st.Recent) != 2 {
		t.Fatalf("not redacted or missing: %v", err)
	}
}

func TestRecentFiltersOnLoad(t *testing.T) {
	c := t.TempDir()
	p := filepath.Join(c, "recent.json")
	for _, b := range []string{"{", `[{"repo":"org/../project"},{"repo":"user/game","name":"/private/path"},{"repo":"User/Game"}]`} {
		if err := os.WriteFile(p, []byte(b), 0600); err != nil {
			t.Fatal(err)
		}
		a := NewApp("test", t.TempDir(), c)
		if b == "{" && len(a.st.Recent) != 0 {
			t.Fatal("malformed list was used")
		}
		if b != "{" && (len(a.st.Recent) != 1 || a.st.Recent[0].Repo != "user/game" || strings.Contains(a.st.Recent[0].Name, "private")) {
			t.Fatalf("unsafe data in list: %+v", a.st.Recent)
		}
	}
}

func TestRecentForgetLast(t *testing.T) {
	c := t.TempDir()
	a := NewApp("test", t.TempDir(), c)
	a.rememberRepo("user/app", "Title")
	if len(a.st.Recent) != 1 {
		t.Fatal("project was not remembered")
	}
	if err := a.forgetRepo("user/app"); err != nil {
		t.Fatal(err)
	}
	if len(a.st.Recent) != 0 || len(NewApp("test", t.TempDir(), c).st.Recent) != 0 {
		t.Fatal("project is still in recent projects")
	}
}

func TestRecentConcurrentAccess(t *testing.T) {
	c := t.TempDir()
	a := NewApp("test", t.TempDir(), c)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			repo := fmt.Sprintf("user/game%d", i)
			a.rememberRepo(repo, "test")
			a.Snapshot()
			if i%2 == 0 {
				if err := a.forgetRepo(repo); err != nil {
					t.Error(err)
				}
			}
		}(i)
	}
	wg.Wait()
	before, _ := json.Marshal(a.st.Recent)
	after, _ := json.Marshal(NewApp("test", t.TempDir(), c).st.Recent)
	if string(before) != string(after) {
		t.Fatalf("state did not match disk: %s vs %s", before, after)
	}
}
