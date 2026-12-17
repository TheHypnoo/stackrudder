package users

import (
	"encoding/json"
	"os"
)

// User is one saved contact.
type User struct {
	Name string `json:"name"`
	Mail string `json:"mail"`
}

// Load reads the users saved at path.
func Load(path string) ([]User, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var all []User
	return all, json.Unmarshal(body, &all)
}

// Save writes users to path.
func Save(path string, all []User) error {
	body, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o600)
}
