package notes

import (
	"encoding/json"
	"net/http"
)

// user is who the gateway in front of us says is calling.
func user(r *http.Request) string { return r.Header.Get("X-User") }

func Handler(s *Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /notes/{id}", func(w http.ResponseWriter, r *http.Request) {
		n, ok := s.Get(r.PathValue("id"))
		if !ok || n.Owner != user(r) {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(n)
	})
	mux.HandleFunc("DELETE /notes/{id}", func(w http.ResponseWriter, r *http.Request) {
		n, ok := s.Get(r.PathValue("id"))
		if !ok || n.Owner != user(r) {
			http.NotFound(w, r)
			return
		}
		s.Delete(n.ID)
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}
