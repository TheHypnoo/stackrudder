// Package accounts registers people and checks their sign-in.
package accounts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"
)

var ErrTaken = errors.New("email already registered")

// Accounts is the content of one file.
type Accounts struct {
	path   string
	hashes map[string]string // by email
}

// Open reads the file. A missing file has no accounts.
func Open(path string) (*Accounts, error) {
	a := &Accounts{path: path, hashes: map[string]string{}}
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	return a, json.Unmarshal(body, &a.hashes)
}

// Register adds an account.
func (a *Accounts) Register(email, password string) error {
	if _, taken := a.find(email); taken {
		return ErrTaken
	}
	a.hashes[email] = hash(password)
	body, err := json.Marshal(a.hashes)
	if err != nil {
		return err
	}
	return os.WriteFile(a.path, body, 0o600)
}

// SignIn reports whether the password belongs to the email.
func (a *Accounts) SignIn(email, password string) bool {
	stored, ok := a.find(email)
	return ok && stored == hash(password)
}

// find ignores capitals, which older accounts were stored with. The exact
// spelling wins, because two of them may differ only in capitals.
func (a *Accounts) find(email string) (string, bool) {
	if stored, ok := a.hashes[email]; ok {
		return stored, true
	}
	for known, stored := range a.hashes {
		if strings.EqualFold(known, email) {
			return stored, true
		}
	}
	return "", false
}

func hash(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}
