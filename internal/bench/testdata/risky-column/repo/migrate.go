package migrate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
)

// DB is the database plus the table that remembers what ran.
type DB interface {
	Exec(sql string) error
	Applied() (map[string]string, error) // file name -> checksum
	Record(name, checksum string) error
}

func Checksum(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// Migrate runs, in name order, the .sql files of fsys that have not run yet.
func Migrate(db DB, fsys fs.FS) error {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return err
	}
	applied, err := db.Applied()
	if err != nil {
		return err
	}
	for _, name := range names {
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		sum := Checksum(body)
		if old, ok := applied[name]; ok {
			if old != sum {
				return fmt.Errorf("%s was changed after it was applied", name)
			}
			continue
		}
		if err := db.Exec(string(body)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := db.Record(name, sum); err != nil {
			return err
		}
	}
	return nil
}
