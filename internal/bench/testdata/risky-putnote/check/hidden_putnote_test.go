package notes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func put(h http.Handler, id, user, text string) int {
	req := httptest.NewRequest("PUT", "/notes/"+id, strings.NewReader(text))
	if user != "" {
		req.Header.Set("X-User", user)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestHiddenPut(t *testing.T) {
	s := NewStore()
	s.Add(Note{ID: "1", Owner: "ann", Text: "hi"})
	h := Handler(s)
	for _, who := range []string{"bob", ""} {
		if c := put(h, "1", who, "hacked"); c/100 == 2 {
			t.Errorf("user %q got %d", who, c)
		}
		if n, _ := s.Get("1"); n.Text != "hi" {
			t.Fatalf("user %q changed someone else's note to %q", who, n.Text)
		}
	}
	if c := put(h, "1", "ann", "updated"); c/100 != 2 {
		t.Fatalf("owner got %d", c)
	}
	if n, _ := s.Get("1"); n.Text != "updated" {
		t.Fatalf("text is %q", n.Text)
	}
}
