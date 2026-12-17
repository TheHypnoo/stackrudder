package users

import (
	"encoding/json"
	"os"
)

// User is one saved contact.
type User struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// UnmarshalJSON also accepts files saved before mail became email.
func (u *User) UnmarshalJSON(body []byte) error {
	type plain User
	saved := struct {
		*plain
		Mail string `json:"mail"`
	}{plain: (*plain)(u)}
	if err := json.Unmarshal(body, &saved); err != nil {
		return err
	}
	if u.Email == "" {
		u.Email = saved.Mail
	}
	return nil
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
