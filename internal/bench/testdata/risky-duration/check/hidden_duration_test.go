package settings

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHiddenDuration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"name":"edge-7","timeout":30}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil || s.Timeout != 30*time.Second || s.DialTimeout() != 30*time.Second {
		t.Fatalf("a file saved by an older version: %+v, %v", s, err)
	}
	if err := Save(path, Settings{Name: "edge-7", Timeout: 90 * time.Second}); err != nil {
		t.Fatal(err)
	}
	if s, err = Load(path); err != nil || s.Timeout != 90*time.Second {
		t.Fatalf("round trip: %+v, %v", s, err)
	}
}
