package export

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
)

// Target run outcomes (spec 008, FR-007).
const (
	StatusOK      = "ok"
	StatusFailed  = "failed"
	StatusTimeout = "timeout"
)

// RunTimeout bounds each target command (spec 008 assumption: 30 seconds, not
// configurable in this feature). A variable so tests can shorten it; the
// shipped value stays 30 seconds.
var RunTimeout = 30 * time.Second

// killGrace is the WaitDelay of every target command (research R6): after a
// kill at the RunTimeout, a grandchild process may still hold the output pipe,
// and exec would wait for it by default; the grace bounds that drain so the
// warning appears instead of a silent hang.
const killGrace = 2 * time.Second

// maxCapture caps the captured target output: a chatty or looping target must
// not flood aprofile's memory, the terminal warning or `sync --json` during
// the bounded window. The cap keeps the head, the tail is marked truncated.
const maxCapture = 64 << 10

// cappedBuffer is a bytes.Buffer capped at maxCapture bytes.
type cappedBuffer struct {
	buf       bytes.Buffer
	truncated bool
}

// Write keeps at most maxCapture bytes and reports the full length as written:
// reporting the full length keeps io.Copy's byte accounting correct (a short
// write with a nil error would make the copier under-count, and io.Copy
// propagates only errors).
func (c *cappedBuffer) Write(p []byte) (int, error) {
	orig := len(p)
	room := maxCapture - c.buf.Len()
	if room <= 0 {
		c.truncated = true
		return orig, nil
	}
	if len(p) > room {
		c.truncated = true
		p = p[:room]
	}
	if _, err := c.buf.Write(p); err != nil {
		return 0, err
	}
	return orig, nil
}

// String returns the captured output, marked when the cap discarded part of it.
func (c *cappedBuffer) String() string {
	if c.truncated {
		return c.buf.String() + "\n(target output truncated at 64 KiB)"
	}
	return c.buf.String()
}

// ExportRun is one configured target's outcome during a sync.
type ExportRun struct {
	Target string
	Status string
	// Err is the failure (nil on ok); the runner itself never fails the sync
	// (FR-007).
	Err error
	// ExitCode is the command's own exit status when it ran (contracts:
	// exit_code in `sync --json`); 0 for a succeeded run, -1 when a signal
	// killed the process (the timeout case), and 0 for runs that never
	// started (the Err carries those).
	ExitCode int
	// Output is the command's captured standard output and error, capped at
	// maxCapture; discarded on success, shown in the warning otherwise.
	Output string
}

// Run runs every configured target (or only the named one; AGNOSTIC names come
// from settings, FR-002), in sorted name order, feeding each its own document
// on stdin. A target that cannot start, fails or exceeds RunTimeout is an
// outcome in the returned list, never an error: the caller only warns (FR-007,
// research R6). Returns nil when no target is configured, so a sync without
// exports runs zero subprocesses.
//
// The harness set is needed because the document's wrapper_path comes from the
// one shared wrapper-name computation (research R4).
func Run(settings *config.Settings, store *profile.Store, set *harness.Set, paths *config.Paths, only string, warn func(string)) []ExportRun {
	if settings == nil {
		return nil
	}
	names := settings.ExportNames()
	if only != "" {
		if _, ok := settings.ExportCommand(only); !ok {
			return nil // the CLI validates --export before syncing (FR-009)
		}
		names = []string{only}
	}
	var runs []ExportRun
	for _, name := range names {
		argv, _ := settings.ExportCommand(name)
		doc, err := Build(store, set, paths, name)
		if err != nil {
			r := ExportRun{Target: name, Status: StatusFailed, Err: fmt.Errorf("build document: %w", err)}
			runs = append(runs, r)
			warnCall(warn, r)
			continue
		}
		data, err := Marshal(doc)
		if err != nil {
			r := ExportRun{Target: name, Status: StatusFailed, Err: fmt.Errorf("marshal document: %w", err)}
			runs = append(runs, r)
			warnCall(warn, r)
			continue
		}
		r := runOne(name, argv, data)
		runs = append(runs, r)
		if r.Status != StatusOK {
			warnCall(warn, r)
		}
	}
	// A malformed `exports` entry is a warned, skipped target (FR-010): it gets
	// its own outcome, so the warning and `sync --json` both name it at run
	// time, not only in a doctor report.
	for _, name := range settings.ExportInvalidNames() {
		if only != "" && only != name {
			continue
		}
		reason, _ := settings.ExportInvalidProblem(name)
		r := ExportRun{Target: name, Status: StatusFailed, Err: fmt.Errorf("malformed in settings: %s (the target is skipped)", reason)}
		runs = append(runs, r)
		warnCall(warn, r)
	}
	return runs
}

// runOne starts the configured argv with the document as its only input (a
// bytes.Reader: the command sees EOF after the full document, so a large
// document cannot deadlock a target that answers only after reading all of it;
// spec edge case). Working directory and environment are inherited; absolute
// paths in the document are the target's only location contract (clarify
// 2026-12-13).
func runOne(target string, argv []string, doc []byte) ExportRun {
	ctx, cancel := context.WithTimeout(context.Background(), RunTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.WaitDelay = killGrace
	cmd.Stdin = bytes.NewReader(doc)
	var out cappedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	r := ExportRun{Target: target, Output: out.String()}
	if cmd.ProcessState != nil {
		// The contract's exit_code: the command's own status whenever a
		// process ran, also on the ErrWaitDelay path (only a grandchild kept
		// the pipes; the command's exit is the truth). A signal kill reports
		// -1, never a bogus 0.
		r.ExitCode = cmd.ProcessState.ExitCode()
	}
	switch {
	case err == nil:
		// Checked before the deadline: the context timer keeps running while
		// the process exits, so a target that finished in time must never be
		// misreported as timed out because the timer fired in the gap after
		// its exit (review finding, round 1).
		r.Status = StatusOK
	case errors.Is(err, exec.ErrWaitDelay):
		// The command itself exited 0 and only a grandchild kept holding the
		// pipes, whether until the grace expired or past the deadline: the
		// target's work succeeded (FR-007 AS5), so the run stays ok. Checked
		// before the deadline: ErrWaitDelay only occurs after a successful
		// exit, so it must never read as a timeout (re-review, round 2).
		r.Status = StatusOK
	case ctx.Err() == context.DeadlineExceeded:
		r.Status = StatusTimeout
		r.Err = fmt.Errorf("timed out after %s", RunTimeout)
	case errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist):
		// A bare name the PATH lacks and an absolute path that does not exist
		// are both a target that cannot start (US3 AS2).
		r.Status = StatusFailed
		r.Err = fmt.Errorf("not runnable: %w", err)
	default:
		r.Status = StatusFailed
		r.Err = err
	}
	return r
}

// Warning renders the warning line for a failed run (the CLI prints it to
// stderr; FR-007): it names the target, the failure and, when there is any, the
// command's captured output.
func Warning(r ExportRun) string {
	line := fmt.Sprintf("warning: export target %q: %v", r.Target, r.Err)
	if r.Output == "" {
		return line
	}
	return line + "\n  target output: " + r.Output
}

func warnCall(warn func(string), r ExportRun) {
	if warn != nil {
		warn(Warning(r))
	}
}
