package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ykoloch/kobza/internal/view"
)

// Folds outlive the session: on closing a saved buffer its folds go to a
// state file, and come back when the file is opened with the same content.

// foldRecord is the folds of one file, valid for the content with Hash.
type foldRecord struct {
	Hash  string      `json:"hash"`
	Folds []view.Fold `json:"folds"`
}

// foldStatePath is the state file: $XDG_STATE_HOME/kobza/folds.json.
func foldStatePath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "kobza", "folds.json")
}

func contentHash(b []byte) string {
	sum := sha1.Sum(b)
	return hex.EncodeToString(sum[:])
}

func readFoldState() map[string]foldRecord {
	state := map[string]foldRecord{}
	if p := foldStatePath(); p != "" {
		if raw, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(raw, &state)
		}
	}
	return state
}

// rememberFolds stores the folds of d, or forgets the file's if there are
// none; a buffer with unsaved changes is left as it was, its folds would
// not fit the file on disk.
func rememberFolds(d *doc) {
	p := foldStatePath()
	if p == "" || d.path == "" || d.buf.Version() != d.saved {
		return
	}
	abs, err := filepath.Abs(d.path)
	if err != nil {
		return
	}
	state := readFoldState()
	if d.folds.Len() == 0 {
		if _, had := state[abs]; !had {
			return
		}
		delete(state, abs)
	} else {
		state[abs] = foldRecord{Hash: contentHash(d.buf.Bytes()), Folds: d.folds.All()}
	}
	raw, err := json.Marshal(state)
	if err != nil || os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	_ = os.WriteFile(p, raw, 0o644)
}

// restoreFolds gives the current buffer the folds stored for its file, if
// its content is still what they were made on.
func (a *App) restoreFolds() {
	if a.path == "" {
		return
	}
	abs, err := filepath.Abs(a.path)
	if err != nil {
		return
	}
	rec, ok := readFoldState()[abs]
	if !ok || rec.Hash != contentHash(a.buf.Bytes()) {
		return
	}
	a.folds.Clear()
	for _, f := range rec.Folds {
		if f.End < a.buf.LineCount() && string(a.buf.Line(f.Start)) == f.Head {
			a.folds.Add(f)
		}
	}
	a.folds.Ver, a.folds.Lines = a.buf.Version(), a.buf.LineCount()
}

// saveAllFolds is rememberFolds for every buffer, at exit.
func (a *App) saveAllFolds() {
	a.stash()
	for _, d := range a.docs {
		rememberFolds(d)
	}
}
