package release

import (
	"os"
	"path/filepath"
	"strings"
)

// Without an explicit recipe only consider data inside the chosen package.
// Never assign one shared data directory to every app in a multi-VPK ZIP.
func assignImplicitData(apps []*Release) {
	byRoot := map[string][]*Release{}
	reserved := map[string]bool{}
	for _, r := range apps {
		byRoot[r.Root] = append(byRoot[r.Root], r)
		for _, f := range r.Copies {
			reserved[strings.ToLower(f.Remote)] = true
		}
	}
	for dir, group := range byRoot {
		var generic []*Release
		for _, r := range group {
			if r.ManualData {
				generic = append(generic, r)
			}
		}
		if len(generic) == 0 {
			continue
		}
		// Match folder names once, not once per file. Duplicate titles
		// are ambiguous even when the VPK filenames differ.
		owners := map[string]*Release{}
		for _, r := range group {
			for _, key := range []string{strings.ToLower(r.TitleID), strings.ToLower(strings.ReplaceAll(r.Name, " ", ""))} {
				if prev, found := owners[key]; found && prev != r {
					owners[key] = nil
				} else {
					owners[key] = r
				}
			}
		}
		_, err := os.Lstat(filepath.Join(dir, "ur0"))
		skipped := err == nil
		var files []Bundled
		for _, sub := range []string{"data", "ux0/data"} {
			p := filepath.Join(dir, sub)
			if sub == "ux0/data" {
				if st, err := os.Lstat(filepath.Join(dir, "ux0")); err != nil || !st.IsDir() {
					continue
				}
				entries, _ := os.ReadDir(filepath.Join(dir, "ux0"))
				for _, e := range entries {
					if e.Name() != "data" {
						skipped = true
					}
				}
			}
			if st, err := os.Lstat(p); err == nil && st.IsDir() {
				files = append(files, expand(p, "ux0:data")...)
			}
		}
		used := map[string]int{}
		for _, f := range files {
			used[strings.ToLower(f.Remote)]++
		}
		for _, f := range files {
			rel := strings.TrimPrefix(f.Remote, "ux0:data/")
			top, _, nested := strings.Cut(rel, "/")
			st, err := os.Lstat(f.Local)
			if !nested || err != nil || !st.Mode().IsRegular() || used[strings.ToLower(f.Remote)] != 1 || reserved[strings.ToLower(f.Remote)] ||
				!validImplicitPath(rel) || strings.EqualFold(top, "cboc-installer") ||
				strings.EqualFold(filepath.Ext(rel), ".vpk") || strings.HasPrefix(top, ".") {
				skipped = true
				continue
			}
			owner := group[0]
			if len(group) > 1 {
				owner = owners[strings.ToLower(top)]
			}
			if owner == nil || !owner.ManualData {
				skipped = true
				continue
			}
			owner.Copies = append(owner.Copies, f)
		}
		for _, r := range generic {
			r.finish()
			r.PreserveBundled = len(r.Copies) > 0
			r.ManualData = !r.PreserveBundled
			if skipped {
				r.Notes = "Some bundled files could not be assigned safely. Check the port's instructions before adding any extra data."
			}
		}
	}
}

func validImplicitPath(rel string) bool {
	if !filepath.IsLocal(filepath.FromSlash(rel)) || strings.ContainsAny(rel, "\\:\r\n") {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || strings.TrimRight(part, " .") != part {
			return false
		}
	}
	return true
}
