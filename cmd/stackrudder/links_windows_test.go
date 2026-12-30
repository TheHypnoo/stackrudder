package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyOldCopiesOfThisProgramAreRemoved(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "claude")
	if err := place(binary, name); err != nil {
		t.Fatal(err)
	}
	old, users := name+".exe"+replaced+"1", name+".exe"+replaced+"notes"
	if err := os.Rename(name+".exe", old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(users, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := place(binary, name); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the old copy is still there")
	}
	if _, err := os.Stat(users); err != nil {
		t.Error("the user's file was removed")
	}
}
