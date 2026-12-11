package launch_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/secret"
	"github.com/rhuss/aprofile/internal/testutil"
)

// wrapperResolve returns what the wrapper's `IFS= read -r` resolution of a file:
// reference yields (internal/secret/render.go ResolveShell).
func wrapperResolve(t *testing.T, path string) string {
	t.Helper()
	snippet := secret.Reference{Kind: secret.KindFile, Value: path, Raw: "file:" + path}.
		ResolveShell("K", "test/x", secret.ShellQuote, "") + `printf '%s' "$K"`
	out, err := exec.Command("/bin/sh", "-c", snippet).Output()
	if err != nil {
		t.Fatalf("wrapper resolution failed: %v", err)
	}
	return string(out)
}

func runShell(t *testing.T, cmd string, env ...string) string {
	t.Helper()
	c := exec.Command("/bin/sh", "-c", cmd)
	c.Env = append([]string{"PATH=/usr/bin:/bin"}, env...)
	out, err := c.Output()
	if err != nil {
		t.Fatalf("key command %q failed: %v", cmd, err)
	}
	return string(out)
}

func TestShellKeyCommandMatchesWrapper(t *testing.T) {
	h := testutil.HermeticHome(t)
	dir := filepath.Join(h.Root, "keys dir")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"plain":       "sk-test-canary\n",
		"backslashes": `sk\test\\key` + "\n",
		"spaces":      "  sk-lead and trail  \n",
		"crlf":        "sk-crlf\r\n",
		"no newline":  "sk-no-newline",
		"two lines":   "first\nsecond\n",
	}
	names := map[string]string{
		"plain":       "plain",
		"backslashes": "back",
		"spaces":      "it's a key",
		"crlf":        "crlf",
		"no newline":  "nonl",
		"two lines":   "two",
	}
	for name, content := range cases {
		path := filepath.Join(dir, names[name])
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		r := secret.Reference{Kind: secret.KindFile, Value: path, Raw: "file:" + path}
		cmd, err := launch.ShellCommand(r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := wrapperResolve(t, path)
		if got := runShell(t, cmd); got != want {
			t.Errorf("%s: shell command printed %q, wrapper resolves %q", name, got, want)
		}
		auth, err := launch.ProviderAuth(r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		args, _ := auth["args"].([]any)
		var sargs []string
		for _, a := range args {
			sargs = append(sargs, a.(string))
		}
		c := exec.Command(auth["command"].(string), sargs...)
		c.Env = []string{"PATH=/usr/bin:/bin"}
		out, err := c.Output()
		if err != nil {
			t.Fatalf("%s: provider auth command failed: %v", name, err)
		}
		if string(out) != want {
			t.Errorf("%s: provider auth printed %q, wrapper resolves %q", name, out, want)
		}
	}
}

func TestShellKeyCommandNoInjection(t *testing.T) {
	h := testutil.HermeticHome(t)
	marker := filepath.Join(h.Root, "pwned")
	for _, base := range []string{"k$(touch " + "pwned)x", "k`touch pwned`x", "k;touch pwned;x", "k' ; touch pwned ; '"} {
		path := filepath.Join(h.Root, base)
		if err := os.WriteFile(path, []byte("sk-safe\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r := secret.Reference{Kind: secret.KindFile, Value: path, Raw: "file:" + path}
		cmd, err := launch.ShellCommand(r)
		if err != nil {
			t.Fatal(err)
		}
		c := exec.Command("/bin/sh", "-c", cmd)
		c.Dir = h.Root
		out, err := c.Output()
		if err != nil || string(out) != "sk-safe" {
			t.Errorf("%q: out=%q err=%v", base, out, err)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("%q: key command executed injected code", base)
		}
	}
}

func TestEnvKeyCommand(t *testing.T) {
	r := secret.Reference{Kind: secret.KindEnv, Value: "MY_KEY", Raw: "env:MY_KEY"}
	cmd, err := launch.ShellCommand(r)
	if err != nil {
		t.Fatal(err)
	}
	if cmd != `[ -n "${MY_KEY:-}" ] || { printf '%s\n' 'aprofile: reference env:MY_KEY is unset or empty' >&2; exit 1; }; printf '%s' "$MY_KEY"` {
		t.Errorf("env command = %s", cmd)
	}
	if got := runShell(t, cmd, `MY_KEY=sk-env\x`); got != `sk-env\x` {
		t.Errorf("env command printed %q", got)
	}
	auth, err := launch.ProviderAuth(r)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"command": "sh", "args": []any{"-c", `[ -n "${MY_KEY:-}" ] || { printf '%s\n' 'aprofile: reference env:MY_KEY is unset or empty' >&2; exit 1; }; printf "%s" "$MY_KEY"`}}
	if !reflect.DeepEqual(auth, want) {
		t.Errorf("provider auth = %#v, want %#v", auth, want)
	}
	for _, bad := range []string{"BAD-NAME", "1X", "X;rm", ""} {
		r := secret.Reference{Kind: secret.KindEnv, Value: bad, Raw: "env:" + bad}
		if _, err := launch.ShellCommand(r); err == nil {
			t.Errorf("ShellCommand accepted variable %q", bad)
		}
		if _, err := launch.ProviderAuth(r); err == nil {
			t.Errorf("ProviderAuth accepted variable %q", bad)
		}
	}
}

func TestProviderAuthFileShape(t *testing.T) {
	r := secret.Reference{Kind: secret.KindFile, Value: "/keys/a b", Raw: "file:/keys/a b"}
	auth, err := launch.ProviderAuth(r)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"command": "sh", "args": []any{
		"-c", `k=; IFS= read -r k < "$1"; [ -n "$k" ] || { printf 'aprofile: reference file:%s is missing, unreadable or empty\n' "$1" >&2; exit 1; }; printf "%s" "$k"`, "aprofile-key", "/keys/a b"}}
	if !reflect.DeepEqual(auth, want) {
		t.Errorf("provider auth = %#v, want %#v", auth, want)
	}
	cmd, _ := launch.ShellCommand(r)
	if cmd != `k=; IFS= read -r k < '/keys/a b'; [ -n "$k" ] || { printf '%s\n' 'aprofile: reference file:/keys/a b is missing, unreadable or empty' >&2; exit 1; }; printf '%s' "$k"` {
		t.Errorf("shell command = %s", cmd)
	}
}

// FINDING-39: like the wrapper, a key command fails closed: a missing, unreadable
// or empty key file (or an empty first line) and an unset or empty env: variable
// exit non-zero with a message naming the reference and print no key, so the
// harness reports the helper failure with its cause.
func TestKeyCommandsFailClosed(t *testing.T) {
	h := testutil.HermeticHome(t)
	empty := filepath.Join(h.Root, "empty-key")
	blank := filepath.Join(h.Root, "blank-first-line")
	unreadable := filepath.Join(h.Root, "unreadable-key")
	for path, content := range map[string]string{empty: "", blank: "\nsk-second-line\n", unreadable: "sk-x\n"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatal(err)
	}
	type tc struct {
		name, msg string
		ref       secret.Reference
		env       []string
	}
	cases := []tc{
		{"missing file", "is missing, unreadable or empty", secret.Reference{Kind: secret.KindFile, Value: filepath.Join(h.Root, "missing"), Raw: "file:" + filepath.Join(h.Root, "missing")}, nil},
		{"empty file", "is missing, unreadable or empty", secret.Reference{Kind: secret.KindFile, Value: empty, Raw: "file:" + empty}, nil},
		{"empty first line", "is missing, unreadable or empty", secret.Reference{Kind: secret.KindFile, Value: blank, Raw: "file:" + blank}, nil},
		{"unset variable", "is unset or empty", secret.Reference{Kind: secret.KindEnv, Value: "MY_KEY", Raw: "env:MY_KEY"}, nil},
		{"empty variable", "is unset or empty", secret.Reference{Kind: secret.KindEnv, Value: "MY_KEY", Raw: "env:MY_KEY"}, []string{"MY_KEY="}},
	}
	if os.Geteuid() != 0 {
		cases = append(cases, tc{"unreadable file", "is missing, unreadable or empty", secret.Reference{Kind: secret.KindFile, Value: unreadable, Raw: "file:" + unreadable}, nil})
	}
	run := func(t *testing.T, form string, c *exec.Cmd, env []string, r secret.Reference, msg string) {
		t.Helper()
		var stderr strings.Builder
		c.Env = append([]string{"PATH=/usr/bin:/bin", "k=LEAKED"}, env...)
		c.Stderr = &stderr
		out, err := c.Output()
		if err == nil {
			t.Errorf("%s exited 0 and printed %q", form, out)
		}
		if len(out) != 0 {
			t.Errorf("%s printed %q", form, out)
		}
		if want := "aprofile: reference " + r.Raw + " " + msg; !strings.Contains(stderr.String(), want) {
			t.Errorf("%s stderr %q lacks %q", form, stderr.String(), want)
		}
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd, err := launch.ShellCommand(c.ref)
			if err != nil {
				t.Fatal(err)
			}
			run(t, "shell form", exec.Command("/bin/sh", "-c", cmd), c.env, c.ref, c.msg)
			auth, err := launch.ProviderAuth(c.ref)
			if err != nil {
				t.Fatal(err)
			}
			var sargs []string
			for _, a := range auth["args"].([]any) {
				sargs = append(sargs, a.(string))
			}
			run(t, "provider-auth form", exec.Command(auth["command"].(string), sargs...), c.env, c.ref, c.msg)
		})
	}
}

// Checkpoint 1 finding: with a missing key file the redirect fails and read never
// runs; an inherited k must not be printed as the key.
func TestKeyCommandMissingFileIgnoresInheritedK(t *testing.T) {
	h := testutil.HermeticHome(t)
	path := filepath.Join(h.Root, "missing-key")
	r := secret.Reference{Kind: secret.KindFile, Value: path, Raw: "file:" + path}
	cmd, err := launch.ShellCommand(r)
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command("/bin/sh", "-c", cmd)
	c.Env = []string{"PATH=/usr/bin:/bin", "k=LEAKED"}
	out, _ := c.Output()
	if string(out) != "" {
		t.Errorf("shell command printed %q for a missing file", out)
	}
	auth, _ := launch.ProviderAuth(r)
	var sargs []string
	for _, a := range auth["args"].([]any) {
		sargs = append(sargs, a.(string))
	}
	c = exec.Command("sh", sargs...)
	c.Env = []string{"PATH=/usr/bin:/bin", "k=LEAKED"}
	out, _ = c.Output()
	if string(out) != "" {
		t.Errorf("provider auth printed %q for a missing file", out)
	}
}
