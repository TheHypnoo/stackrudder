package main

import (
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"io"
	"os"

	"github.com/TheHypnoo/stackrudder/internal/policy"
)

// Checks parse bounded files, never run project code or shell commands.
func localChecks(work string) func(context.Context, []policy.Check) bool {
	return func(ctx context.Context, checks []policy.Check) bool {
		root, err := os.OpenRoot(work)
		if err != nil {
			return false
		}
		defer root.Close()
		for _, c := range checks {
			if ctx.Err() != nil || !validFile(root, c) {
				return false
			}
		}
		return true
	}
}

func validFile(root *os.Root, c policy.Check) bool {
	const limit = 4 << 20
	info, err := root.Stat(c.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return false
	}
	file, err := root.Open(c.Path)
	if err != nil {
		return false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(data) > limit {
		return false
	}
	switch c.Kind {
	case "json_valid":
		return json.Valid(data)
	case "go_syntax":
		_, err := parser.ParseFile(token.NewFileSet(), c.Path, data, parser.SkipObjectResolution)
		return err == nil
	}
	return false
}
