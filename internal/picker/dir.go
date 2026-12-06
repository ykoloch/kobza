package picker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// workspaceMarkers mark a project's root, as in Helix.
var workspaceMarkers = []string{".git", ".svn", ".jj", ".helix"}

// Workspace is the project root dir is in: the nearest folder up from dir
// holding .git, .svn, .jj or .helix; dir itself if none does.
func Workspace(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	for d := abs; ; {
		for _, m := range workspaceMarkers {
			if _, err := os.Stat(filepath.Join(d, m)); err == nil {
				return d
			}
		}
		parent := filepath.Dir(d)
		if parent == d {
			return abs
		}
		d = parent
	}
}

// IsDir tells a Dir entry naming a folder: it ends in "/".
func IsDir(entry string) bool { return strings.HasSuffix(entry, "/") }

// Dir lists one level of dir for the file explorer, like Helix's: "../"
// first unless dir is the filesystem root, then folders with a trailing
// "/", then files, each group by name. Hidden entries are skipped.
func Dir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var dirs, files []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if isDir(dir, e) {
			dirs = append(dirs, name+"/")
		} else {
			files = append(files, name)
		}
	}
	slices.Sort(dirs)
	slices.Sort(files)

	var out []string
	if abs, err := filepath.Abs(dir); err == nil && filepath.Dir(abs) != abs {
		out = append(out, "../")
	}
	return append(append(out, dirs...), files...), nil
}

// isDir follows a symlink to tell whether e is a folder.
func isDir(dir string, e os.DirEntry) bool {
	if e.Type()&os.ModeSymlink == 0 {
		return e.IsDir()
	}
	info, err := os.Stat(filepath.Join(dir, e.Name()))
	return err == nil && info.IsDir()
}
