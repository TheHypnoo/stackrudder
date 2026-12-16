package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/adapters/codex"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
)

func terminal(args []string, in io.Reader, out io.Writer) error {
	request := in
	if args[0] == "collect" {
		f, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer f.Close()
		request = f
	}
	var r policy.Request
	dec := json.NewDecoder(request)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("expected a single request")
	}
	if args[0] == "run" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		trial, err := codex.Execute(ctx, r, args[2], args[3], args[1] == "--live-write")
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(trial)
	}
	session, err := orchestration.Prepare(r, codex.Terminal{})
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	if args[0] == "plan" {
		return enc.Encode(session.Invocation)
	}
	trial, err := session.Collect(in)
	if err != nil {
		return err
	}
	return enc.Encode(trial)
}
