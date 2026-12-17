package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetch(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "hi") }))
	defer s.Close()
	if body, err := Fetch(s.URL); body != "hi" || err != nil {
		t.Fatalf("%q, %v", body, err)
	}
}
