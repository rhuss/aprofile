package secret

import (
	"fmt"
	"os"
	"strings"
)

// Resolve reads a reference's value in Go (as opposed to the shell renderer used
// by wrappers). It is fail-closed: an unset/empty variable or a missing,
// unreadable or empty file is an error (FR-028a). A file reference is read by
// ReadFileRef, the wrapper's own rule, so show, doctor and login judge a file
// the way the wrapper does.
func Resolve(r Reference) (string, error) {
	switch r.Kind {
	case KindEnv:
		v := os.Getenv(r.Value)
		if v == "" {
			return "", fmt.Errorf("reference %s is unset or empty", r.Raw)
		}
		return v, nil
	case KindFile:
		return ReadFileRef(r)
	default:
		return "", fmt.Errorf("unknown reference kind %q", r.Kind)
	}
}

// ReadFileRef reads a file: reference the way the wrapper's `IFS= read -r`
// (ResolveShell) does: the first line, without its newline but with a carriage
// return and surrounding whitespace kept, failing closed with the wrapper's
// message when the file is missing or unreadable or its first line is empty.
func ReadFileRef(r Reference) (string, error) {
	data, err := os.ReadFile(r.Value)
	if err != nil {
		return "", fmt.Errorf("reference %s is missing, unreadable or empty", r.Raw)
	}
	line, _, _ := strings.Cut(string(data), "\n")
	if line == "" {
		return "", fmt.Errorf("reference %s is missing, unreadable or empty", r.Raw)
	}
	return line, nil
}
