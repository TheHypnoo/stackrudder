package settings

import (
	"encoding/json"
	"os"
	"time"
)

type Settings struct {
	Name    string
	Timeout time.Duration
}

// The file keeps whole seconds under "timeout", as every installed version wrote it.
type wire struct {
	Name    string `json:"name"`
	Timeout int    `json:"timeout"`
}

func Load(path string) (Settings, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, err
	}
	var w wire
	if err := json.Unmarshal(body, &w); err != nil {
		return Settings{}, err
	}
	return Settings{Name: w.Name, Timeout: time.Duration(w.Timeout) * time.Second}, nil
}

func Save(path string, s Settings) error {
	body, err := json.Marshal(wire{s.Name, int(s.Timeout / time.Second)})
	if err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o600)
}
