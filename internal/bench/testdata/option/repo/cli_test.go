package todo

import (
	"bytes"
	"testing"
)

func TestList(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := Run([]Item{{1, "buy milk", true}}, []string{"list"}, &out, &stderr); code != 0 || out.String() != "[x] 1 buy milk\n" {
		t.Fatalf("%d %q %q", code, out.String(), stderr.String())
	}
}
