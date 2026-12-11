#!/bin/sh
# Builds the sandbox the README demo is recorded in: a throwaway git repo
# with one Go file, a clean config and a theme. Run: . docs/demo/setup.sh
# (sourced, so the cd and XDG_CONFIG_HOME stay in the calling shell).
export XDG_CONFIG_HOME=$(mktemp -d)
mkdir -p "$XDG_CONFIG_HOME/kobza"
cat > "$XDG_CONFIG_HOME/kobza/config.toml" <<'TOML'
theme = "github_dark"

[editor]
line-number = "absolute"
TOML

cd "$(mktemp -d)" || return
git init -q
git config user.email demo@example.com
git config user.name demo
cat > go.mod <<'MOD'
module demo

go 1.27
MOD
cat > main.go <<'GO'
package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Item is one thing in the store.
type Item struct {
	Name  string
	Price float64
	Count int
}

// Store keeps the items by name.
type Store struct {
	items map[string]Item
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{items: map[string]Item{}}
}

// Add puts an item in the store, or adds to the count it already has.
func (s *Store) Add(name string, price float64, count int) error {
	if count <= 0 {
		return errors.New("count must be positive")
	}
	it := s.items[name]
	it.Name, it.Price = name, price
	it.Count += count
	s.items[name] = it
	return nil
}

// Names lists the item names in order.
func (s *Store) Names() []string {
	names := make([]string, 0, len(s.items))
	for name := range s.items {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Total is the value of everything in the store.
func (s *Store) Total() float64 {
	var sum float64
	for _, it := range s.items {
		sum += it.Price * float64(it.Count)
	}
	return sum
}

func main() {
	s := NewStore()
	_ = s.Add("apple", 0.5, 10)
	_ = s.Add("pear", 0.75, 4)
	fmt.Println(strings.Join(s.Names(), ", "), s.Total())
}
GO
mkdir -p handlers store
printf 'package handlers\n\n// User is the account a request belongs to.\ntype User struct{ Name string }\n' > handlers/user.go
printf 'package handlers\n\n// Login checks a name and a password.\nfunc Login(name, pass string) bool { return name != "" && pass != "" }\n' > handlers/login.go
printf 'package store\n\n// Open connects to the database.\nfunc Open(dsn string) error { return nil }\n' > store/db.go
printf '# demo\n' > README.md
git add -A && git commit -qm init
# an uncommitted change, so the gutter has bars to show
sed -i 's/count must be positive/count must be above zero/' main.go
sed -i '/it.Count += count/a\	// the total grows with the count' main.go
