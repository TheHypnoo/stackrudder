package codex

import (
	"fmt"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
)

type Terminal struct{}

func WithReviewSchema(inv orchestration.Invocation, path string) orchestration.Invocation {
	args := []string{inv.Argv[0], inv.Argv[1], "--output-schema", path}
	inv.Argv = append(args, inv.Argv[2:]...)
	return inv
}

func (Terminal) Prepare(p policy.Plan) orchestration.Invocation {
	return orchestration.Invocation{
		Argv:  []string{"codex", "exec", "--json", "--model=" + p.Model, "-c", fmt.Sprintf("model_reasoning_effort=%q", p.Effort), "-"},
		Stdin: p.Prompt,
	}
}
