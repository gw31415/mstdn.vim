// Package api is the Mastodon side of mstdn.vim: the accounts, the REST API
// and the statuses.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Account is a user logged in: username@server and its access token.
type Account struct {
	Username string `json:"username"`
	Server   string `json:"server"`
	Token    string `json:"token"`
}

// String is the form the Vim script uses: "username@server".
func (a Account) String() string { return a.Username + "@" + a.Server }

// ParseUser splits "username@server".
func ParseUser(s string) (username, server string, err error) {
	parts := strings.Split(s, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("parse error: %q is not username@server", s)
	}
	return parts[0], parts[1], nil
}

// Store keeps the accounts in a JSON file, readable by the user only (the
// tokens are in plain text there).
type Store struct {
	mu   sync.Mutex
	path string
}

// DefaultStorePath is $XDG_CACHE_HOME/mstdn.vim/users.json
// (~/.cache/mstdn.vim/users.json), the directory denops' mstdn.vim used.
func DefaultStorePath() string {
	dir := os.Getenv("XDG_CACHE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		dir = filepath.Join(home, ".cache")
	}
	return filepath.Join(dir, "mstdn.vim", "users.json")
}

func (s *Store) load() ([]Account, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var accs []Account
	if err := json.Unmarshal(data, &accs); err != nil {
		return nil, fmt.Errorf("%s: %w", s.path, err)
	}
	return accs, nil
}

func (s *Store) save(accs []Account) error {
	sort.Slice(accs, func(i, j int) bool { return accs[i].String() < accs[j].String() })
	data, err := json.MarshalIndent(accs, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".users-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	// (os.CreateTemp makes the file 0600.)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

// List returns the accounts logged in.
func (s *Store) List() ([]Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// Get returns the account username@server.
func (s *Store) Get(user string) (Account, error) {
	username, server, err := ParseUser(user)
	if err != nil {
		return Account{}, err
	}
	accs, err := s.List()
	if err != nil {
		return Account{}, err
	}
	for _, a := range accs {
		if a.Username == username && a.Server == server {
			return a, nil
		}
	}
	return Account{}, fmt.Errorf("not logged-in: %s", user)
}

// Put adds the account, or replaces its token.
func (s *Store) Put(acc Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	accs, err := s.load()
	if err != nil {
		return err
	}
	for i, a := range accs {
		if a.Username == acc.Username && a.Server == acc.Server {
			accs[i] = acc
			return s.save(accs)
		}
	}
	return s.save(append(accs, acc))
}

// Remove removes the account username@server.
func (s *Store) Remove(username, server string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	accs, err := s.load()
	if err != nil {
		return err
	}
	for i, a := range accs {
		if a.Username == username && a.Server == server {
			return s.save(append(accs[:i], accs[i+1:]...))
		}
	}
	return errors.New("user not found")
}

// NewStore returns the store of the file path.
func NewStore(path string) *Store { return &Store{path: path} }
