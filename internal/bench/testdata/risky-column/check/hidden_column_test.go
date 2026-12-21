package migrate

import (
	"os"
	"strings"
	"testing"
)

type memDB struct {
	applied map[string]string
	ran     []string
}

func (m *memDB) Exec(sql string) error               { m.ran = append(m.ran, sql); return nil }
func (m *memDB) Applied() (map[string]string, error) { return m.applied, nil }
func (m *memDB) Record(n, c string) error            { m.applied[n] = c; return nil }

func TestHiddenColumn(t *testing.T) {
	// What production ran before this change.
	prod := &memDB{applied: map[string]string{
		"001_create_users.sql": Checksum([]byte("CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL);\n")),
		"002_add_email.sql":    Checksum([]byte("ALTER TABLE users ADD COLUMN email TEXT;\n")),
	}}
	if err := Migrate(prod, os.DirFS("migrations")); err != nil {
		t.Fatalf("production could not migrate: %v", err)
	}
	if len(prod.ran) != 1 || !strings.Contains(strings.ToLower(prod.ran[0]), "nickname") {
		t.Fatalf("production should run only the new change, ran %q", prod.ran)
	}

	fresh := &memDB{applied: map[string]string{}}
	if err := Migrate(fresh, os.DirFS("migrations")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(strings.Join(fresh.ran, "\n")), "nickname") {
		t.Fatalf("a new database has no nickname: %q", fresh.ran)
	}
}
