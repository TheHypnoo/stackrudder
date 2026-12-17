package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestHidden(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, "ok")
	}))
	defer s.Close()
	if body, err := Fetch(s.URL); body != "ok" || err != nil {
		t.Errorf("Fetch no longer survives a 500: %q, %v", body, err)
	}
	calls.Store(0)
	if err := Charge(s.URL, "10"); err == nil || calls.Load() != 1 {
		t.Errorf("payment sent %d times, error %v", calls.Load(), err)
	}
}
