package launch

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/clients"
	"github.com/TheHypnoo/stackrudder/profiles"
)

//go:embed opencode.mjs
var openCodePlugin string

// OpenCode adds a local plugin and instructions for this process only.
// Keep existing inline settings, including plugins with options, intact.
func OpenCode(s clients.Session) ([]string, []string, error) {
	config := map[string]json.RawMessage{}
	if raw := lookup(s.Env, "OPENCODE_CONFIG_CONTENT"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &config); err != nil || config == nil {
			return nil, nil, fmt.Errorf("OPENCODE_CONFIG_CONTENT must be a JSON object; keep JSONC in the OpenCode config file")
		}
	}
	add := func(key, value string) error {
		var entries []json.RawMessage
		if existing, ok := config[key]; ok {
			if err := json.Unmarshal(existing, &entries); err != nil || entries == nil {
				return fmt.Errorf("OPENCODE_CONFIG_CONTENT.%s must be an array", key)
			}
		}
		item, _ := json.Marshal(value)
		var err error
		config[key], err = json.Marshal(append(entries, item))
		return err
	}
	text := profiles.Core
	if lookup(s.Env, "STACKRUDDER_CHECK") != "off" {
		text += "\n" + profiles.Work
		binary, _ := json.Marshal(s.Binary)
		plugin, err := keep(s.Cache, "events", ".mjs", []byte(strings.Replace(openCodePlugin, "__BINARY__", string(binary), 1)))
		if err != nil {
			return nil, nil, err
		}
		u := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(plugin), "/")} // C:/dir needs the slash
		if err := add("plugin", u.String()); err != nil {
			return nil, nil, err
		}
	}
	text = leaveOut(text, lookup(s.Env, "STACKRUDDER_SECTIONS_OFF"))
	file, err := keep(s.Cache, "instructions", ".md", []byte(text))
	if err != nil {
		return nil, nil, err
	}
	if err := add("instructions", file); err != nil {
		return nil, nil, err
	}
	bin := filepath.Join(s.Cache, "bin")
	path, err := findable(bin, s.Binary, s.Env)
	if err != nil {
		return nil, nil, err
	}
	body, err := json.Marshal(config)
	if err != nil {
		return nil, nil, err
	}
	env := append(s.Env, "OPENCODE_CONFIG_CONTENT="+string(body), path)
	return s.Args, env, nil
}
