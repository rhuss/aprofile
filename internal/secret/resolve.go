package secret

import (
	"bufio"
	"errors"
	"fmt"
	"io"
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
// message when the file is missing or unreadable or its first line is empty. A
// last line without a newline counts as a line. Like read, it stops at the first
// newline, so a file backed by a pipe whose writer stays open is not read to its
// end.
func ReadFileRef(r Reference) (string, error) {
	fail := fmt.Errorf("reference %s is missing, unreadable or empty", r.Raw)
	f, err := os.Open(r.Value)
	if err != nil {
		return "", fail
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fail
	}
	line = strings.TrimSuffix(line, "\n")
	if line == "" {
		return "", fail
	}
	return line, nil
}
