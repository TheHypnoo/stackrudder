package settings

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/profiles"
)

func TestSavedSettingsApplyOnlyWhenTheVariableIsUnset(t *testing.T) {
	home := t.TempDir()
	if err := Save(home, map[string]string{"STACKRUDDER_MCP": "engram,codegraph", "STACKRUDDER_CHECK": "always", "STACKRUDDER_ADVISOR": ""}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(home)
	if err != nil || got["STACKRUDDER_MCP"] != "engram,codegraph" || len(got) != 2 {
		t.Fatalf("Load = %v, %v; an empty value means the default and is not kept", got, err)
	}
	t.Setenv("STACKRUDDER_CHECK", "off")
	os.Unsetenv("STACKRUDDER_MCP")
	t.Cleanup(func() { os.Unsetenv("STACKRUDDER_MCP") })
	if err := Apply(home, ""); err != nil {
		t.Fatal(err)
	}
	if v := os.Getenv("STACKRUDDER_MCP"); v != "engram,codegraph" {
		t.Errorf("STACKRUDDER_MCP = %q, want the saved value", v)
	}
	if v := os.Getenv("STACKRUDDER_CHECK"); v != "off" {
		t.Errorf("STACKRUDDER_CHECK = %q, the variable set by the user wins", v)
	}
}

func TestNoFileMeansNoSettings(t *testing.T) {
	got, err := Load(t.TempDir())
	if err != nil || len(got) != 0 {
		t.Fatalf("Load = %v, %v", got, err)
	}
}

func TestOnlyKnownSettingsAreSaved(t *testing.T) {
	if err := Save(t.TempDir(), map[string]string{"PATH": "/x"}); err == nil {
		t.Fatal("an unknown name was saved")
	}
}

func TestProjectValuesComeBetweenTheEnvironmentAndTheGeneralOnes(t *testing.T) {
	home := t.TempDir()
	if err := Save(home, map[string]string{"STACKRUDDER_CHECK": "always", "STACKRUDDER_MCP": "all"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveProject(home, "/src/shop", "STACKRUDDER_CHECK", "auto"); err != nil {
		t.Fatal(err)
	}
	if err := SaveProject(home, "/src/shop", "STACKRUDDER_REVIEW_MODEL", "haiku"); err != nil {
		t.Fatal(err)
	}
	if err := SaveProject(home, "/src/shop", "NOPE", "x"); err == nil {
		t.Error("an unknown name was saved")
	}
	t.Setenv("STACKRUDDER_CHECK", "")
	os.Unsetenv("STACKRUDDER_CHECK")
	t.Setenv("STACKRUDDER_MCP", "")
	os.Unsetenv("STACKRUDDER_MCP")
	t.Setenv("STACKRUDDER_REVIEW_MODEL", "opus") // set by the user
	if err := Apply(home, "/src/shop"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"STACKRUDDER_CHECK": "auto", "STACKRUDDER_MCP": "all", "STACKRUDDER_REVIEW_MODEL": "opus"} {
		if got := os.Getenv(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if err := SaveProject(home, "/src/shop", "STACKRUDDER_CHECK", ""); err != nil {
		t.Fatal(err)
	}
	if own, err := Project(home, "/src/shop"); err != nil || own["STACKRUDDER_CHECK"] != "" || own["STACKRUDDER_REVIEW_MODEL"] != "haiku" {
		t.Errorf("after removing one value: %v %v", own, err)
	}
}

// A wrong value is refused when it is saved, not found out when a session starts.
func TestValuesAreChecked(t *testing.T) {
	home := t.TempDir()
	for value, ok := range map[string]bool{"auto": true, "sometimes": false, "": true} {
		if err := Save(home, map[string]string{"STACKRUDDER_CHECK": value}); (err == nil) != ok {
			t.Errorf("STACKRUDDER_CHECK=%q: %v", value, err)
		}
	}
	for value, ok := range map[string]bool{"90": true, "0": false, "ten": false, "99999": false} {
		if err := SaveProject(home, "/src/shop", "STACKRUDDER_WORK_DAYS", value); (err == nil) != ok {
			t.Errorf("STACKRUDDER_WORK_DAYS=%q: %v", value, err)
		}
	}
}

func TestEverySettingHasALabelAndAGroup(t *testing.T) {
	for _, s := range Known {
		if s.Label == "" || !slices.Contains(Groups, s.Group) {
			t.Errorf("%s: label %q, group %q", s.Name, s.Label, s.Group)
		}
	}
}

func TestSectionsAreTheInstructionHeadings(t *testing.T) {
	i := slices.IndexFunc(Known, func(s Setting) bool { return s.Name == "STACKRUDDER_SECTIONS_OFF" })
	for _, name := range Known[i].Choices {
		if !strings.Contains(strings.ToLower(profiles.Core+profiles.Work), "\n## "+name+"\n") {
			t.Errorf("no section %q", name)
		}
	}
	if Known[i].Check("memory,long work") != nil || Known[i].Check("memory,lunch") == nil {
		t.Error("a list of sections is not checked by name")
	}
}

// A project can keep the blocks that the user turned off everywhere else.
func TestProjectTurnsTheGuardBackOn(t *testing.T) {
	home := t.TempDir()
	t.Setenv("STACKRUDDER_GUARD", "") // restored at the end
	os.Unsetenv("STACKRUDDER_GUARD")
	if err := errors.Join(Save(home, map[string]string{"STACKRUDDER_GUARD": "off"}), SaveProject(home, "/project", "STACKRUDDER_GUARD", "on"), Apply(home, "/project")); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("STACKRUDDER_GUARD"); got != "on" {
		t.Errorf("the project got %q", got)
	}
}
