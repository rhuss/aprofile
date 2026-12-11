package secret_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/secret"
)

// Resolve reads a file: reference by the wrapper's own rule (`IFS= read -r`), so
// show, doctor and login judge a key file exactly as the wrapper does: a carriage
// return is kept, and only an empty first line, a missing or an unreadable file
// fails, with the wrapper's message.
func TestResolveFileMatchesWrapperRead(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name, content, want string
		fails               bool
	}{
		{"plain", "sk-key\n", "sk-key", false},
		{"no newline", "sk-key", "sk-key", false},
		{"crlf", "sk-key\r\n", "sk-key\r", false},
		{"only crlf", "\r\n", "\r", false},
		{"spaces kept", "  sk-key  \nsecond\n", "  sk-key  ", false},
		{"empty file", "", "", true},
		{"empty first line", "\nsk-key\n", "", true},
	} {
		path := filepath.Join(dir, strings.ReplaceAll(c.name, " ", "-"))
		if err := os.WriteFile(path, []byte(c.content), 0o600); err != nil {
			t.Fatal(err)
		}
		ref := secret.Reference{Kind: secret.KindFile, Value: path, Raw: "file:" + path}
		got, err := secret.Resolve(ref)
		shell, shellOK := shellRead(t, ref)
		switch {
		case c.fails:
			if err == nil || !strings.Contains(err.Error(), "reference file:"+path+" is missing, unreadable or empty") {
				t.Errorf("%s: Resolve = %q, %v; want the wrapper's failure", c.name, got, err)
			}
			if shellOK {
				t.Errorf("%s: the wrapper accepted what Resolve rejects", c.name)
			}
		default:
			if err != nil || got != c.want {
				t.Errorf("%s: Resolve = %q, %v; want %q", c.name, got, err, c.want)
			}
			if !shellOK || shell != got {
				t.Errorf("%s: wrapper read %q (ok %v), Resolve %q", c.name, shell, shellOK, got)
			}
		}
	}
	missing := filepath.Join(dir, "missing")
	if _, err := secret.Resolve(secret.Reference{Kind: secret.KindFile, Value: missing, Raw: "file:" + missing}); err == nil ||
		!strings.Contains(err.Error(), "is missing, unreadable or empty") {
		t.Errorf("missing file: %v", err)
	}
}

// shellRead resolves ref with the wrapper's shell lines and returns the value.
func shellRead(t *testing.T, ref secret.Reference) (string, bool) {
	t.Helper()
	script := ref.CheckShell("v", "p/x", secret.ShellQuote, "") + "printf '%s' \"$v\"\n"
	out, err := exec.Command("/bin/sh", "-c", script).Output()
	return string(out), err == nil
}
