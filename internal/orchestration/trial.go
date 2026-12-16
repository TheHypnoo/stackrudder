// Package orchestration connects a policy decision to one terminal trial.
package orchestration

import (
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
	"io"
)

type Invocation struct {
	Argv  []string `json:"argv"`
	Stdin string   `json:"stdin"`
}

type Terminal interface {
	Prepare(policy.Plan) Invocation
	ReadTurn(io.Reader) (replay.Measurements, error)
}

type Session struct {
	Invocation Invocation
	request    policy.Request
	terminal   Terminal
}

func Prepare(request policy.Request, terminal Terminal) (Session, error) {
	p, err := policy.Resolve(request)
	if err != nil {
		return Session{}, err
	}
	return Session{Invocation: terminal.Prepare(p), request: request, terminal: terminal}, nil
}

// Collect records a requested launch. Usage alone cannot identify its model.
func (s Session) Collect(stream io.Reader) (replay.Trial, error) {
	m, err := s.terminal.ReadTurn(stream)
	if err != nil {
		return replay.Trial{}, err
	}
	r := s.request
	return replay.Trial{Client: "stackrudder", Controls: r.Controls, Measurements: &m,
		Events: []replay.Event{{Kind: "launch", ID: r.ID, Model: r.Controls.Model, Origin: "host"}}}, nil
}
