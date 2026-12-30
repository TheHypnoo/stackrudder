package launch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/TheHypnoo/stackrudder/profiles"
)

// A system is another setup in the user's clients, such as Gentle AI: instructions, hooks,
// agents and skills that would do StackRudder's job a second time. Its parts stay
// installed and are off only in StackRudder's sessions. Paths are relative to the home
// directory.
type system struct {
	Name       string
	Detect     string   // a path that exists when it is installed
	Block      string   // its marked text in instruction files: <!-- BLOCK:id --> ... <!-- /BLOCK:id -->
	Command    string   // the program its hooks run, which does nothing in a session
	Styles     []string // Claude output styles of its own
	Agents     []string // Claude agents of its own
	Skills     []string
	SkillsFrom struct{ File, Key string } // a JSON file that lists more of its skills under Key
}

var commandName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// RecordsDir is where StackRudder keeps its own files.
func RecordsDir(env []string) string {
	if own := lookup(env, "STACKRUDDER_HOME"); own != "" {
		return own
	}
	return filepath.Join(homeDir(env), ".stackrudder")
}

// systems returns the systems StackRudder knows and those in the user's systems.json.
func systems(env []string) ([]system, error) {
	var all []system
	if err := json.Unmarshal(profiles.Systems, &all); err != nil {
		return nil, err
	}
	file := filepath.Join(RecordsDir(env), "systems.json")
	body, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		var mine []system
		if err := json.Unmarshal(body, &mine); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for _, s := range mine {
			if s.Command != "" && !commandName.MatchString(s.Command) {
				return nil, fmt.Errorf("%s: %q is not the name of a command", file, s.Command)
			}
		}
		all = append(all, mine...)
	}
	return all, nil
}

// installed reports whether the system is here: its path exists or the text has its blocks.
func (s system) installed(home, text string) bool {
	if s.Block != "" && strings.Contains(text, "<!-- "+s.Block+":") {
		return true
	}
	if s.Detect == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(home, s.Detect))
	return err == nil
}

// skills returns its skills, the listed ones and those its own record names.
func (s system) skills(home string) []string {
	names := slices.Clone(s.Skills)
	if s.SkillsFrom.File == "" {
		return names
	}
	var record map[string]json.RawMessage
	var more []string
	if body, err := os.ReadFile(filepath.Join(home, s.SkillsFrom.File)); err == nil && json.Unmarshal(body, &record) == nil {
		_ = json.Unmarshal(record[s.SkillsFrom.Key], &more) // without the record only the listed ones are off
	}
	return append(names, more...)
}

// withoutBlocks keeps only what the user wrote. Blocks can be nested.
func withoutBlocks(body, name string) (string, error) {
	start, end := "<!-- "+name+":", "<!-- /"+name+":"
	var own []string
	open := ""
	for line := range strings.Lines(body) {
		mark := strings.TrimSpace(line)
		switch {
		case open == "" && strings.HasPrefix(mark, start):
			open = strings.TrimPrefix(mark, start)
		case open == "" && strings.HasPrefix(mark, end):
			return "", fmt.Errorf("unexpected %s", mark)
		case open == "":
			own = append(own, line)
		case mark == end+open:
			open = ""
		}
	}
	if open != "" {
		return "", fmt.Errorf("block %s%s is not closed", start, open)
	}
	return strings.TrimSpace(strings.Join(own, "")), nil
}

// ownText removes the blocks of every installed system and reports whether there were any.
func ownText(body string, installed []system) (string, bool, error) {
	text := body
	for _, s := range installed {
		if s.Block == "" {
			continue
		}
		var err error
		if text, err = withoutBlocks(text, s.Block); err != nil {
			return "", false, fmt.Errorf("%s: %w", s.Name, err)
		}
	}
	text = strings.TrimSpace(text)
	return text, text != strings.TrimSpace(body), nil
}

// silence puts a program that does nothing in bin for each installed system's command,
// and removes the ones of systems that are gone. ext is ".cmd" for a client that does not
// run hooks with sh.
func silence(bin, ext string, all, installed []system) error {
	for _, s := range all {
		if s.Command == "" {
			continue
		}
		file := filepath.Join(bin, s.Command+ext)
		if slices.ContainsFunc(installed, func(i system) bool { return i.Command == s.Command }) {
			body := "#!/bin/sh\necho '" + s.Command + " is off in StackRudder sessions' >&2\nexit 0\n"
			if ext == ".cmd" {
				body = "@echo " + s.Command + " is off in StackRudder sessions 1>&2\r\n@exit /b 0\r\n"
			}
			if err := write(file, []byte(body), 0o700); err != nil {
				return err
			}
		} else if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// installedSystems returns all systems and the ones installed here, seen in text.
func installedSystems(env []string, text string) (all, installed []system, err error) {
	if all, err = systems(env); err != nil {
		return nil, nil, err
	}
	home := homeDir(env)
	for _, s := range all {
		if s.installed(home, text) {
			installed = append(installed, s)
		}
	}
	return all, installed, nil
}
