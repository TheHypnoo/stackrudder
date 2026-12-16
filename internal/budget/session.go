// Package budget counts attempts in a trusted, private local session directory.
package budget

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

type Status struct {
	Limit int `json:"limit"`
	Used  int `json:"used"`
}

func Create(dir string, limit int) error {
	if limit < 1 {
		return fmt.Errorf("limit must be positive")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	// Follow the same filesystem traversal as Mkdir, including link/../.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.OpenFile("limit", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(strconv.Itoa(limit))
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func Read(dir string) (Status, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Status{}, err
	}
	defer root.Close()
	return status(root)
}

func status(root *os.Root) (Status, error) {
	data, err := root.ReadFile("limit")
	if err != nil {
		return Status{}, err
	}
	limit, err := strconv.Atoi(string(data))
	if err != nil || limit < 1 {
		return Status{}, fmt.Errorf("invalid session limit")
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return Status{}, err
	}
	s := Status{Limit: limit}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "attempt-") {
			s.Used++
		}
	}
	return s, nil
}

// Reserve consumes one slot before dispatch. Exclusive directory creation
// arbitrates both repeated IDs and concurrent contenders for the last slot.
func Reserve(dir, id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("missing launch ID")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	s, err := status(root)
	if err != nil {
		return err
	}
	if s.Used >= s.Limit {
		return fmt.Errorf("session budget exhausted")
	}
	key := fmt.Sprintf("id-%x", sha256.Sum256([]byte(id)))
	if err := root.Mkdir(key, 0700); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("launch ID already claimed")
		}
		return err
	}
	for i := s.Used; i < s.Limit; i++ {
		err := root.Mkdir("attempt-"+strconv.Itoa(i), 0700)
		if err == nil {
			return nil
		}
		if !os.IsExist(err) {
			return err
		}
	}
	return fmt.Errorf("session budget exhausted")
}
