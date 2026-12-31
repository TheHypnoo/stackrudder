package finish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Windows does not replace a file that another process has open.
func TestProgressWaitsForAReader(t *testing.T) {
	e := session{dir: t.TempDir()}
	if err := e.progress("running", true); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(filepath.Join(e.dir, progressFile))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { reader.Close() })
	if err := e.progress("completed: pass", false); err != nil {
		t.Fatal(err)
	}
	if p, err := readProgress(e.dir); err != nil || p.Status != "completed: pass" {
		t.Errorf("%+v %v", p, err)
	}
}

func TestProgressIsReadWhileItChanges(t *testing.T) {
	e := session{dir: t.TempDir()}
	if err := e.progress("running", true); err != nil {
		t.Fatal(err)
	}
	stop, failed := make(chan struct{}), make(chan error, 1)
	go func() {
		defer close(failed)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if p, err := readProgress(e.dir); err != nil || !strings.HasPrefix(p.Status, "running") {
				t.Errorf("read %+v", p)
				failed <- err
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	for range 200 {
		if err := e.progress("running", true); err != nil {
			t.Error(err)
			break
		}
	}
	close(stop)
	if err := <-failed; err != nil {
		t.Error("reader:", err)
	}
}
