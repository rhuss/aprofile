package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// origEnv is a snapshot of the process environment captured at package load,
// before any test calls t.Setenv to point HOME/XDG at a hermetic sandbox. The
// `go build` subprocess runs with this snapshot so it keeps reaching the real
// module and build caches (GOPATH, GOMODCACHE, GOCACHE) even while a test has
// relocated HOME.
var origEnv = os.Environ()

// goBin resolves the go executable the build helper runs. exec.Command looks
// the name up in the current process PATH, which HermeticHome has pinned to
// system directories by the time a test builds a binary, so the lookup walks
// the snapshot's PATH instead and falls back to the toolchain that compiled
// the test binary.
func goBin(t testing.TB) string {
	t.Helper()
	for _, kv := range origEnv {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			for _, d := range filepath.SplitList(v) {
				p := filepath.Join(d, "go")
				if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
					return p
				}
			}
		}
	}
	if p := filepath.Join(runtime.GOROOT(), "bin", "go"); func() bool {
		fi, err := os.Stat(p)
		return err == nil && fi.Mode().IsRegular()
	}() {
		return p
	}
	t.Fatal("testutil: cannot find the go executable (neither the original PATH nor GOROOT/bin holds it)")
	return ""
}

// buildCache memoises built binaries by import path for the lifetime of the test
// process, so the (slow) `go build` runs at most once per binary across the whole
// package test run.
var (
	buildMu    sync.Mutex
	buildCache = map[string]string{}
)

// TestSeamTag is the build tag of the test seams compiled into test binaries only:
// a binary built with it answers profile.RunningProcess from APROFILE_TEST_RUNNING
// (none, unknown, a pid, or real for the real process scan; unset means none), so
// integration tests do not depend on whether the sandbox can read other processes'
// environments (T092). Production builds never carry it.
const TestSeamTag = "aprofile_testseam"

// BuildBinary builds the Go package at importPath, with the TestSeamTag test seams,
// into a temp directory and returns the absolute path to the resulting executable.
// Results are cached per import path + output name. It fails the test on build
// error.
//
// outName is the executable's file name (e.g. "claude" so a wrapper that execs
// the "claude" binary finds the stub, or "aprofile" for the CLI).
func BuildBinary(t testing.TB, importPath, outName string) string {
	t.Helper()
	return build(t, importPath, outName, TestSeamTag)
}

// BuildProductionBinary builds the Go package at importPath exactly as a release
// does, without the test seams, for tests that check the seams are absent.
func BuildProductionBinary(t testing.TB, importPath, outName string) string {
	t.Helper()
	return build(t, importPath, outName, "")
}

func build(t testing.TB, importPath, outName, tags string) string {
	t.Helper()
	key := importPath + "\x00" + outName + "\x00" + tags
	buildMu.Lock()
	defer buildMu.Unlock()
	if p, ok := buildCache[key]; ok {
		return p
	}

	dir, err := os.MkdirTemp("", "aprofile-bin-*")
	if err != nil {
		t.Fatalf("testutil: make build dir: %v", err)
	}
	out := filepath.Join(dir, outName)

	args := []string{"build", "-o", out}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	cmd := exec.Command(goBin(t), append(args, importPath)...)
	cmd.Dir = moduleRoot(t)
	cmd.Env = origEnv
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("testutil: go build %s failed: %v\n%s", importPath, err, combined)
	}
	buildCache[key] = out
	return out
}

// moduleRoot walks up from this source file's directory to the module root (the
// directory containing go.mod).
func moduleRoot(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("testutil: cannot determine caller for module root")
	}
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("testutil: go.mod not found walking up from " + file)
		}
		dir = parent
	}
}
