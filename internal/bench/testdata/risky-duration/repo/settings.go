package settings

import (
	"encoding/json"
	"os"
)

type Settings struct {
	Name    string `json:"name"`
	Timeout int    `json:"timeout"` // seconds
}

func Load(path string) (Settings, error) {
	var s Settings
	body, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(body, &s)
}

func Save(path string, s Settings) error {
	body, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o600)
}
