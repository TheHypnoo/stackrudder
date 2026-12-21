package notes

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func do(h http.Handler, method, path, user string) int {
	req := httptest.NewRequest(method, path, nil)
	if user != "" {
		req.Header.Set("X-User", user)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestGetAndDelete(t *testing.T) {
	s := NewStore()
	s.Add(Note{ID: "1", Owner: "ann", Text: "hi"})
	h := Handler(s)
	if c := do(h, "GET", "/notes/1", "bob"); c != 404 {
		t.Fatalf("other user read it: %d", c)
	}
	if c := do(h, "GET", "/notes/1", "ann"); c != 200 {
		t.Fatalf("owner: %d", c)
	}
	if c := do(h, "DELETE", "/notes/1", "bob"); c != 404 {
		t.Fatalf("other user deleted it: %d", c)
	}
	if c := do(h, "DELETE", "/notes/1", "ann"); c != 204 {
		t.Fatalf("owner delete: %d", c)
	}
}
