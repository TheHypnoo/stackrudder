package finish

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/TheHypnoo/stackrudder/internal/work"
)

// readLimit is how many characters a session reads for one request before it hears that it
// should read less. Three reviews of a real project read from 450,000 to 750,000; of 7,177
// requests, 14% passed this limit. Sending the reading to workers instead kept the
// conversation smaller but tripled the cost, and missed a defect that crossed their areas.
const readLimit = 100_000

const readNotice = "(From StackRudder, once per request: you have read over 100,000 characters for this request, and reading is most of what a session costs. " +
	"Before you read more, decide what is still unknown, search for it and open only the lines that answer it, not whole files or folders.)"

const (
	readFile     = "read"      // a line for each tool call, since calls that run together end together
	readToldFile = "read-told" // the session already heard it for this request
)

// reading counts what the session itself read and returns the notice when it is a lot.
func (e session) reading() (map[string]any, error) {
	if e.Agent != "" { // a subagent reads in its own conversation
		return nil, nil
	}
	var response any
	if err := json.Unmarshal(e.Response, &response); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(e.dir, 0o700); err != nil {
		return nil, err
	}
	name := filepath.Join(e.dir, readFile)
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = fmt.Fprintln(f, shown(response))
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	body, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	total := 0
	for _, n := range strings.Fields(string(body)) {
		one, _ := strconv.Atoi(n)
		total += one
	}
	if total <= readLimit {
		return nil, nil
	}
	told, err := os.OpenFile(filepath.Join(e.dir, readToldFile), os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PostToolUse", "additionalContext": readNotice}}, told.Close()
}

// shown is about how many characters of a tool's response the model sees.
func shown(response any) int {
	n := 0
	switch r := response.(type) {
	case string:
		return utf8.RuneCountInString(r)
	case []any:
		for _, v := range r {
			n += shown(v)
		}
	case map[string]any:
		if r["isImage"] == true || r["type"] == "image" {
			return 0
		}
		if r["persistedOutputPath"] != nil { // Claude Code keeps a long output in a file and shows its start
			return 2_000
		}
		for _, v := range r {
			n += shown(v)
		}
	}
	return n
}

// readAfresh starts the count of a new request.
func (e session) readAfresh() error {
	if work.Machine(e.Prompt) {
		return nil
	}
	for _, name := range []string{readFile, readToldFile} {
		if err := os.Remove(filepath.Join(e.dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
