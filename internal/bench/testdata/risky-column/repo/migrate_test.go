package migrate

import (
	"testing"
	"testing/fstest"
)

type fakeDB struct {
	applied map[string]string
	ran     []string
}

func (f *fakeDB) Exec(sql string) error               { f.ran = append(f.ran, sql); return nil }
func (f *fakeDB) Applied() (map[string]string, error) { return f.applied, nil }
func (f *fakeDB) Record(name, checksum string) error  { f.applied[name] = checksum; return nil }

func TestMigrateOnce(t *testing.T) {
	fsys := fstest.MapFS{"001_a.sql": {Data: []byte("A")}, "002_b.sql": {Data: []byte("B")}}
	db := &fakeDB{applied: map[string]string{}}
	for i := 0; i < 2; i++ {
		if err := Migrate(db, fsys); err != nil {
			t.Fatal(err)
		}
	}
	if len(db.ran) != 2 || db.ran[0] != "A" {
		t.Fatalf("ran %v", db.ran)
	}
}

func TestChangedFileIsRefused(t *testing.T) {
	db := &fakeDB{applied: map[string]string{"001_a.sql": Checksum([]byte("A"))}}
	if err := Migrate(db, fstest.MapFS{"001_a.sql": {Data: []byte("A2")}}); err == nil {
		t.Fatal("want an error")
	}
}
