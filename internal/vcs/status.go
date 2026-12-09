package vcs

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ChangeKind is what happened to a file since the last commit.
type ChangeKind int

const (
	FileUntracked ChangeKind = iota + 1
	FileAdded                // new, and in the index
	FileChanged
	FileDeleted
	FileRenamed
	FileConflict
)

// Change is one changed file. Paths are absolute; From is the old path of a
// renamed file.
type Change struct {
	Kind       ChangeKind
	Path, From string
}

// Status lists the files changed in the repository holding dir, by path:
// what git status says, staged or not. Error if dir is not in a repository
// or git is not installed.
func Status(dir string) ([]Change, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	run := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		return cmd.Output()
	}
	// the top as dir spells it: --show-toplevel gives the real path, and a
	// folder reached through a link (every temp folder on macOS) would then
	// not contain the files its own status lists
	up, err := run("rev-parse", "--show-cdup")
	if err != nil {
		return nil, errors.New("not a git repository")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	top := filepath.Join(abs, strings.TrimSpace(string(up)))
	out, err := run("status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	return parseStatus(out, top), nil
}

// parseStatus reads `git status --porcelain=v1 -z`: entries "XY path" cut
// at NUL, a rename or copy followed by the old path as an entry of its own.
// Paths in it are from the repository's top.
func parseStatus(out []byte, top string) []Change {
	var changes []Change
	entries := bytes.Split(out, []byte{0})
	for i := 0; i < len(entries); i++ {
		e := string(entries[i])
		if len(e) < 4 {
			continue
		}
		x, y, path := e[0], e[1], filepath.Join(top, e[3:])
		c := Change{Path: path}
		switch {
		case x == '?' && y == '?':
			c.Kind = FileUntracked
		case x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D'):
			c.Kind = FileConflict
		case x == 'R' || y == 'R':
			c.Kind = FileRenamed
		case x == 'D' || y == 'D':
			c.Kind = FileDeleted
		case x == 'A' || x == 'C':
			c.Kind = FileAdded
		default:
			c.Kind = FileChanged
		}
		if x == 'R' || y == 'R' || x == 'C' || y == 'C' {
			i++ // the old path
			if i < len(entries) {
				c.From = filepath.Join(top, string(entries[i]))
			}
		}
		changes = append(changes, c)
	}
	return changes
}
