package todo

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func call(items []Item, args ...string) (int, string, string) {
	var out, stderr bytes.Buffer
	code := Run(items, args, &out, &stderr)
	return code, out.String(), stderr.String()
}

func TestHidden(t *testing.T) {
	items := []Item{{1, "buy <milk>", true}, {2, "rest", false}}
	code, out, _ := call(items, "list", "--json")
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || len(got) != 2 {
		t.Fatalf("%d %q %v", code, out, err)
	}
	if len(got[0]) != 3 || got[0]["id"] != 1.0 || got[0]["title"] != "buy <milk>" || got[0]["done"] != true || got[1]["done"] != false {
		t.Errorf("got %v", got)
	}
	for _, empty := range [][]Item{nil, {}} {
		if code, out, _ := call(empty, "list", "--json"); code != 0 || strings.TrimSpace(out) != "[]" {
			t.Errorf("empty list: %d %q", code, out)
		}
	}
	if code, out, _ := call(items, "list"); code != 0 || out != "[x] 1 buy <milk>\n[ ] 2 rest\n" {
		t.Errorf("plain list: %d %q", code, out)
	}
	for _, args := range [][]string{{"show", "1", "--json"}, {"show", "--json", "1"}, {"list", "--nope"}} {
		if code, out, stderr := call(items, args...); code != 1 || out != "" || stderr == "" {
			t.Errorf("%v must still be rejected: %d %q", args, code, out)
		}
	}
}
