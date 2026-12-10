package sdk

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// Result is what one report command printed and how it exited.
type Result struct {
	Records []Rec // stdout, record by record
	// Code is the exit code: 0 ok, 1 problems, 2 usage, 3 couldn't do the
	// work. From one of report's own write commands, 3 means a file changed
	// while it wrote and nothing was written, so running it again is safe;
	// from a plugin, 3 means its work failed, perhaps partway, so it isn't.
	// Call never retries: only the caller knows which it ran.
	Code   int
	Stderr string // the text report wrote for people
}

// Problems are the problem records in the result's records.
func (r Result) Problems() []Problem {
	var out []Problem
	for _, rec := range r.Records {
		if rec.Kind != "problem" {
			continue
		}
		var p Problem
		if json.Unmarshal(rec.Raw, &p) == nil {
			out = append(out, p)
		}
	}
	return out
}

// Stale reports whether a write was refused because something changed
// since it was read (rule rev): read again and decide again. report never
// retries on its own.
func (r Result) Stale() bool {
	for _, p := range r.Problems() {
		if p.Rule == "rev" {
			return true
		}
	}
	return false
}

// Call runs Bin() with args, feeding it stdin (nil for none), and returns
// what it printed. A command that runs and exits non-zero is a Result
// with that Code, not an error: the error is for an report that couldn't be
// started, a canceled ctx, or output that isn't records.
//
//	res, err := sdk.Call(ctx, nil, "finding", "get", "F-001")
//
// It is Caller{}.Call: a plugin calls back into the report that started it.
func Call(ctx context.Context, stdin io.Reader, args ...string) (Result, error) {
	return Caller{}.Call(ctx, stdin, args...)
}

// A Caller says how to start report, for a program that runs report itself
// rather than being started by it: an editor, a TUI, CI tooling. The zero
// Caller is how Call starts it.
type Caller struct {
	Bin string   // the report to run; empty is Bin()
	Dir string   // the folder to run it in; empty is this process's
	Env []string // its whole environment, as exec.Cmd.Env; nil is this process's

	// ProcessGroup starts report in a process group of its own, and when ctx
	// is done kills the whole group: report, the plugin it became, and what
	// that started, which would otherwise outlive the call. The group is
	// out of the terminal's reach, so Ctrl-C no longer stops it: use it in
	// a program that handles keys itself, not in a plugin, whose report must
	// stop when the user stops the pipeline. Unix only; elsewhere it is
	// ignored.
	ProcessGroup bool
}

// waitDelay is how long Call keeps reading report's output after report has
// exited, or after ctx is done, while something report started holds the
// pipes open.
const waitDelay = time.Second

// Call runs report as c says, with args, feeding it stdin (nil for none).
// See the package function Call.
func (c Caller) Call(ctx context.Context, stdin io.Reader, args ...string) (Result, error) {
	bin := c.Bin
	if bin == "" {
		bin = Bin()
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = c.Dir, c.Env, stdin
	cmd.WaitDelay = waitDelay
	if c.ProcessGroup {
		inGroup(cmd)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	canceled := err != nil && ctx.Err() != nil
	if canceled && c.ProcessGroup && cmd.Process != nil {
		killGroup(cmd.Process.Pid) // what report started, if report itself had already exited
	}
	res := Result{Stderr: errOut.String()}
	ee, exited := errors.AsType[*exec.ExitError](err)
	switch {
	case err == nil:
	case canceled:
		return res, fmt.Errorf("report %v: %w", args, ctx.Err())
	case exited:
		res.Code = ee.ExitCode()
	case errors.Is(err, exec.ErrWaitDelay):
		// report exited 0; something it started held the pipes past waitDelay.
	default:
		return res, fmt.Errorf("report %v: %w", args, err)
	}
	for rec, err := range Records(&out) {
		if err != nil {
			return res, fmt.Errorf("report %v: %w", args, err)
		}
		res.Records = append(res.Records, rec)
	}
	return res, nil
}

// Settings reads the plugin's settings into v, which holds its defaults:
// the user's ~/.config/report/plugins/<plugin>/config.yaml with the report's
// x-<plugin> section of report.yaml laid over it, as report config get --merged
// gives them. Members neither sets keep their defaults; parse flags after,
// so they win. plugin is the command name, as in report <plugin>.
func Settings(plugin string, v any) error {
	return settings(context.Background(), plugin, v)
}

func settings(ctx context.Context, plugin string, v any) error {
	member := "x-" + plugin
	res, err := Call(ctx, nil, "config", "get", "--merged", "--json", member)
	if err != nil {
		return err
	}
	if res.Code != 0 {
		if ps := res.Problems(); len(ps) > 0 {
			return fmt.Errorf("settings: %s", ps[0].Message)
		}
		return fmt.Errorf("settings: report config get exited %d: %s", res.Code, bytes.TrimSpace([]byte(res.Stderr)))
	}
	for _, rec := range res.Records {
		if rec.Kind != "config" {
			continue
		}
		var m map[string]jsontext.Value
		if err := json.Unmarshal(rec.Raw, &m); err != nil {
			return fmt.Errorf("settings: %w", err)
		}
		raw, ok := m[member]
		if !ok || string(raw) == "null" {
			return nil // nothing set: the defaults stand
		}
		if err := json.Unmarshal(raw, v); err != nil {
			return fmt.Errorf("settings: %s: %w", member, err)
		}
		return nil
	}
	return nil
}
