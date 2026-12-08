package vcs

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Base is the text of the file at path as the last commit has it; false
// when git doesn't know the file (outside a repository, untracked, no
// commits yet) or isn't installed.
func Base(path string) ([]byte, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// "./name" is relative to the folder git runs in, so the repository's
	// root and the file's place in it don't matter
	cmd := exec.CommandContext(ctx, "git", "show", "HEAD:./"+filepath.Base(abs))
	cmd.Dir = filepath.Dir(abs)
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	return out, true
}

// Stamp changes when the commit the file is compared with may have
// changed: a commit, a checkout or a reset made in another terminal. ""
// outside a repository. It only stats a few files, so it is cheap enough
// to ask on every frame.
func Stamp(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	gitDir := findGitDir(filepath.Dir(abs))
	if gitDir == "" {
		return ""
	}
	common := gitDir
	if data, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		common = filepath.Join(gitDir, strings.TrimSpace(string(data)))
	}
	files := []string{
		filepath.Join(gitDir, "HEAD"),
		filepath.Join(gitDir, "index"),
		filepath.Join(common, "packed-refs"),
	}
	// the branch's own ref moves on a commit even when the index doesn't
	if head, err := os.ReadFile(filepath.Join(gitDir, "HEAD")); err == nil {
		if ref, ok := strings.CutPrefix(strings.TrimSpace(string(head)), "ref: "); ok {
			files = append(files, filepath.Join(common, ref))
		}
	}
	var sb strings.Builder
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil {
			fmt.Fprintf(&sb, "%d.%d;", fi.ModTime().UnixNano(), fi.Size())
		} else {
			sb.WriteString("-;")
		}
	}
	return sb.String()
}
