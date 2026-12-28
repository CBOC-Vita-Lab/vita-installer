package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/CBOC-Vita-Lab/vita-installer/internal/release"
)

// Refresh the selected inventory before sending anything. Never follow
// a newly substituted source outside the chosen tree or a link on a card.
func extraItem(b release.Bundled, root, drive string) (item, error) {
	rel := strings.TrimPrefix(b.Remote, "ux0:data/")
	parts := strings.Split(rel, "/")
	if root == "" || rel == b.Remote || len(parts) < 2 || strings.EqualFold(parts[0], "cboc-installer") || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return item{}, fmt.Errorf("invalid game data destination %q", b.Remote)
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\:\r\n") || strings.TrimRight(part, " .") != part {
			return item{}, fmt.Errorf("invalid game data path %q", b.Remote)
		}
	}
	real, err := filepath.EvalSymlinks(b.Local)
	if err != nil {
		return item{}, fmt.Errorf("choose the data folder again: %w", err)
	}
	inside, err := filepath.Rel(root, real)
	if err != nil || !filepath.IsLocal(inside) {
		return item{}, fmt.Errorf("data file moved outside the selected folder: %s", b.Remote)
	}
	st, err := os.Lstat(b.Local)
	if err != nil || !st.Mode().IsRegular() || st.Size() != b.Size {
		return item{}, fmt.Errorf("data file changed: %s. Choose the folder again", b.Remote)
	}
	if drive != "" {
		p := drive
		for _, part := range append([]string{"data"}, parts...) {
			p = filepath.Join(p, part)
			info, err := os.Lstat(p)
			if os.IsNotExist(err) {
				break
			}
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				return item{}, fmt.Errorf("check the destination on your Vita: %s", b.Remote)
			}
		}
	}
	return item{local: real, remote: b.Remote, size: b.Size, onlyIfMissing: true, extra: true}, nil
}
