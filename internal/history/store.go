// Package history keeps workflow reservations and sanitized results in SQLite.
package history

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
)

type Store struct{ Dir string }
type Entry struct {
	ReservedAt string               `json:"reserved_at_utc"`
	Key        string               `json:"launch_hash"`
	Index      int                  `json:"step"`
	Result     orchestration.Result `json:"result"`
}
type History struct {
	Limit    int     `json:"limit"`
	Reserved int     `json:"reserved"`
	Entries  []Entry `json:"entries"`
}

const schema = `
BEGIN IMMEDIATE;
CREATE TABLE session(cap INTEGER NOT NULL CHECK(cap>0));
INSERT INTO session VALUES(%d);
CREATE TABLE steps(
 launch TEXT NOT NULL, seq INTEGER NOT NULL, report TEXT NOT NULL,
 reserved_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY(launch,seq)
);
CREATE TRIGGER reserve BEFORE INSERT ON steps BEGIN
 SELECT RAISE(ABORT,'budget exhausted') WHERE
 (SELECT count(*) FROM steps)>=(SELECT cap FROM session);
END;
COMMIT;`

func Create(dir string, limit int) error {
	if limit <= 0 {
		return fmt.Errorf("limit must be positive")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	_, err := (Store{dir}).sql(context.Background(), "rwc", fmt.Sprintf(schema, limit))
	return err
}

// SQL text is fixed except integers, SHA-256 keys and hex-encoded JSON.
// No user-controlled text is interpreted as shell commands or SQL.
func (s Store) sql(parent context.Context, mode, query string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sqlite3", "-batch", "-bail", "-init", os.DevNull, "file:workflow.db?mode="+mode)
	cmd.Dir = s.Dir
	cmd.Stdin = strings.NewReader(".timeout 5000\n" + query + "\n")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		switch {
		case strings.Contains(stderr.String(), "budget exhausted"):
			return nil, fmt.Errorf("workflow budget exhausted")
		case strings.Contains(stderr.String(), "UNIQUE constraint"):
			return nil, fmt.Errorf("launch ID already reserved")
		default:
			return nil, fmt.Errorf("workflow database unavailable: %w", err)
		}
	}
	return out, nil
}

func encode(r orchestration.Result) string {
	data, _ := json.Marshal(r)
	return fmt.Sprintf("CAST(X'%x' AS TEXT)", data)
}

func (s Store) Reserve(ctx context.Context, id string, steps []policy.Step) error {
	if len(steps) == 0 {
		return fmt.Errorf("empty workflow")
	}
	var sql strings.Builder
	sql.WriteString("BEGIN IMMEDIATE;\n")
	for i, step := range steps {
		r := orchestration.Result{Role: step.Role, Requested: step.Model, Effort: step.Effort, Status: "reserved"}
		fmt.Fprintf(&sql, "INSERT INTO steps(launch,seq,report) VALUES('%x',%d,%s);\n", sha256.Sum256([]byte(id)), i, encode(r))
	}
	sql.WriteString("COMMIT;")
	_, err := s.sql(ctx, "rw", sql.String())
	return err
}

func (s Store) Start(ctx context.Context, id string, index int) error {
	q := fmt.Sprintf("UPDATE steps SET report=json_set(report,'$.status','running') WHERE launch='%x' AND seq=%d AND json_extract(report,'$.status')='reserved'; SELECT changes();", sha256.Sum256([]byte(id)), index)
	return s.transition(ctx, q)
}

func (s Store) Finish(ctx context.Context, id string, index int, r orchestration.Result) error {
	q := fmt.Sprintf("UPDATE steps SET report=%s WHERE launch='%x' AND seq=%d AND json_extract(report,'$.status')='running'; SELECT changes();", encode(r), sha256.Sum256([]byte(id)), index)
	return s.transition(ctx, q)
}

func (s Store) transition(ctx context.Context, q string) error {
	out, err := s.sql(ctx, "rw", q)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) != "1" {
		return fmt.Errorf("no pending step")
	}
	return nil
}

// Remaining is a planning hint. Reserve still arbitrates competing launches
// atomically; an outdated preview never authorizes overspending.
func (s Store) Remaining(ctx context.Context) (int, error) {
	out, err := s.sql(ctx, "rw", "SELECT cap - (SELECT count(*) FROM steps) FROM session;")
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid session capacity")
	}
	return n, nil
}

func (s Store) Read() (History, error) {
	// SQLite may need to roll back a hot journal before the first SELECT.
	// Use rw, not rwc: inspecting history must never create a database.
	out, err := s.sql(context.Background(), "rw", `SELECT json_object('limit',(SELECT cap FROM session),'reserved',count(*),
 'entries',json_group_array(json_object('reserved_at_utc',reserved_at,'launch_hash',launch,'step',seq,'result',json(report))))
 FROM (SELECT * FROM steps ORDER BY rowid);`)
	if err != nil {
		return History{}, err
	}
	var h History
	if err := json.Unmarshal(out, &h); err != nil {
		return History{}, err
	}
	return h, nil
}
