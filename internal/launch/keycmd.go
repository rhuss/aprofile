package launch

import (
	"fmt"

	"github.com/rhuss/aprofile/internal/secret"
)

// Key commands (FR-006, research R5): the harness runs them under /bin/sh, so they
// use the wrapper's own `IFS= read -r` and print exactly the value the wrapper
// resolves for the same reference (backslashes, surrounding whitespace and a
// carriage return kept; only the first line). Like the wrapper, they fail closed:
// a file: reference that is missing, unreadable or has an empty first line, or an
// env: variable that is unset or empty, exits non-zero with a message naming the
// reference, so the harness reports the helper failure with its cause instead of
// sending an empty key. They hold a path or a variable name, never a key value
// (Principle IV).

// fileReadScript is the provider-auth script; the path arrives as "$1", so no
// profile value is ever part of the script text, the message included.
const fileReadScript = `k=; IFS= read -r k < "$1"; [ -n "$k" ] || { printf 'aprofile: reference file:%s is missing, unreadable or empty\n' "$1" >&2; exit 1; }; printf "%s" "$k"`

// ShellCommand returns the shell-form key command (Claude Code apiKeyHelper) for a
// reference. The path and the message are single-quoted and a variable name
// validated, so no value can inject shell code (FR-006, spec 001 FR-028b).
func ShellCommand(r secret.Reference) (string, error) {
	switch r.Kind {
	case secret.KindFile:
		if r.Value == "" {
			return "", fmt.Errorf("reference %s: empty path", r.Raw)
		}
		msg := secret.ShellQuote(fmt.Sprintf("aprofile: reference %s is missing, unreadable or empty", r.Raw))
		return fmt.Sprintf(`k=; IFS= read -r k < %s; [ -n "$k" ] || { printf '%%s\n' %s >&2; exit 1; }; printf '%%s' "$k"`, secret.ShellQuote(r.Value), msg), nil
	case secret.KindEnv:
		if !secret.ValidEnvVarName(r.Value) {
			return "", fmt.Errorf("reference %s: invalid variable name", r.Raw)
		}
		return envReadScript(r.Value, `'%s'`), nil
	}
	return "", fmt.Errorf("reference %s: unknown kind %q", r.Raw, r.Kind)
}

// envReadScript prints a validated variable, failing closed when it is unset or
// empty; format is the quoted printf format of the value (the shell form and
// the provider-auth form quote it differently).
func envReadScript(name, format string) string {
	return fmt.Sprintf(`[ -n "${%s:-}" ] || { printf '%%s\n' 'aprofile: reference env:%s is unset or empty' >&2; exit 1; }; printf %s "$%s"`, name, name, format, name)
}

// ProviderAuth returns the provider-auth table (Codex [model_providers.<p>.auth]):
// command "sh" with the read script and the path as a separate argument, or the
// env form printing the validated variable.
func ProviderAuth(r secret.Reference) (map[string]any, error) {
	switch r.Kind {
	case secret.KindFile:
		if r.Value == "" {
			return nil, fmt.Errorf("reference %s: empty path", r.Raw)
		}
		return map[string]any{"command": "sh", "args": []any{"-c", fileReadScript, "aprofile-key", r.Value}}, nil
	case secret.KindEnv:
		if !secret.ValidEnvVarName(r.Value) {
			return nil, fmt.Errorf("reference %s: invalid variable name", r.Raw)
		}
		return map[string]any{"command": "sh", "args": []any{"-c", envReadScript(r.Value, `"%s"`)}}, nil
	}
	return nil, fmt.Errorf("reference %s: unknown kind %q", r.Raw, r.Kind)
}
