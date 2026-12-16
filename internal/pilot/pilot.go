package pilot

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/adapters/codex"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

var clients = []string{"native", "gentle_ai", "stackrudder"}

func scenario(kind, client, model, effort string) (policy.Request, map[string]string, error) {
	r := policy.Request{ID: kind + "-" + client, Kind: kind, Controls: replay.Controls{Task: kind, Model: model, Effort: effort, Safety: "isolated-workspace", Checks: "Only edit queue.go. All supplied tests must pass unchanged."}}
	code, tests := source, smoke
	switch kind {
	case "lookup":
		r.Objective = "Identify where the queue rejects a job at capacity and explain the comparison."
		r.Controls.Safety = "read-only"
		r.Controls.Checks = "Cite the file, line and function. Leave all files unchanged."
	case "bug":
		r.Objective = "Fix the off-by-one error that lets jobs start at capacity."
		code = strings.Replace(source, "active < limit", "active <= limit", 1)
		tests += atLimit
	case "feature":
		r.Objective = "Add Remaining(active, limit int) int returning free slots, never below zero. Keep Ready unchanged."
		tests += atLimit + remaining
	default:
		return r, nil, fmt.Errorf("unknown pilot task")
	}
	r.Controls.Snapshot = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(module+"\x00"+code+"\x00"+tests)))
	if _, err := policy.Resolve(r); err != nil {
		return r, nil, err
	}
	return r, map[string]string{"go.mod": module, "queue.go": code, "queue_test.go": tests}, nil
}

// Build never copies the developer's checkout, home directory or provider state.
func Build(dir, model, effort string, create bool) ([]string, error) {
	files := map[string]string{}
	var order []string
	for i, kind := range []string{"lookup", "bug", "feature"} {
		for j := range clients {
			client := clients[(i+j)%len(clients)]
			r, src, err := scenario(kind, client, model, effort)
			if err != nil {
				return nil, err
			}
			slot := kind + "/" + client
			order = append(order, slot)
			raw, err := json.MarshalIndent(r, "", "  ")
			if err != nil {
				return nil, err
			}
			files[slot+"/request.json"] = string(raw) + "\n"
			files[slot+"/prompt.txt"] = r.Objective + "\n" + r.Controls.Checks + "\nWork directly without delegation. Do not publish or install anything.\n"
			for name, data := range src {
				files[slot+"/work/"+name] = data
			}
		}
	}
	files["order.txt"] = strings.Join(order, "\n") + "\n"
	if create {
		if err := os.Mkdir(dir, 0700); err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if create {
		for _, slot := range order {
			if err := root.MkdirAll(slot+"/work", 0700); err != nil {
				return nil, err
			}
		}
		for path, data := range files {
			f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return nil, err
			}
			_, writeErr := f.WriteString(data)
			closeErr := f.Close()
			if writeErr != nil {
				return nil, writeErr
			}
			if closeErr != nil {
				return nil, closeErr
			}
		}
	}
	if err := verify(root, files, order); err != nil {
		return nil, err
	}
	return order, nil
}

func verify(root *os.Root, files map[string]string, order []string) error {
	dirs := map[string]bool{".": true}
	git := map[string]bool{}
	for _, slot := range order {
		kind, _, _ := strings.Cut(slot, "/")
		dirs[kind], dirs[slot], dirs[slot+"/work"] = true, true, true
		git[slot+"/work/.git"] = true
	}
	var seen []fs.FileInfo
	err := fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if git[path] {
				return fs.SkipDir
			}
			if dirs[path] {
				return nil
			}
		}
		expected, ok := files[path]
		if !ok || !d.Type().IsRegular() {
			return fmt.Errorf("unexpected entry: %s", path)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() != int64(len(expected)) {
			return fmt.Errorf("changed file: %s", path)
		}
		for _, other := range seen {
			if os.SameFile(info, other) {
				return fmt.Errorf("shared file: %s", path)
			}
		}
		seen = append(seen, info)
		data, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) != expected {
			return fmt.Errorf("changed file: %s", path)
		}
		delete(files, path)
		return nil
	})
	if err != nil {
		return err
	}
	for path := range files {
		return fmt.Errorf("missing file: %s", path)
	}
	return nil
}

// Collect normalizes a caller-attributed, single-turn capture. The stream
// does not prove which environment or model actually ran.
func Collect(kind, client, model, effort string, in io.Reader) (replay.Trial, error) {
	var zero replay.Trial
	if !slices.Contains(clients, client) {
		return zero, fmt.Errorf("unknown pilot client")
	}
	r, _, err := scenario(kind, client, model, effort)
	if err != nil {
		return zero, err
	}
	o, err := codex.Observe(in)
	if err != nil {
		return zero, err
	}
	return replay.Trial{Client: client, Controls: r.Controls, Events: []replay.Event{{Kind: "launch", ID: r.ID, Model: model}}, Measurements: &o.Measurements}, nil
}
