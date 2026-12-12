//go:build unix

package secret_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/rhuss/aprofile/internal/secret"
)

// R2-21: a file: reference is read up to its first newline, as the wrapper's
// `IFS= read -r` reads it, not to the end of the file: a reference backed by a
// pipe whose writer stays open after the credential line returns that line
// instead of blocking show, doctor and login.
func TestReadFileRefStopsAtFirstNewline(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "key-pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	release := make(chan struct{})
	defer close(release)
	go func() {
		w, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer w.Close()
		_, _ = w.WriteString("sk-pipe-key\nsecond line")
		<-release // the writer stays open until the test ends
	}()
	type result struct {
		v   string
		err error
	}
	done := make(chan result, 1)
	go func() {
		v, err := secret.ReadFileRef(secret.Reference{Kind: secret.KindFile, Value: fifo, Raw: "file:" + fifo})
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		if r.err != nil || r.v != "sk-pipe-key" {
			t.Errorf("ReadFileRef = %q, %v; want the first line", r.v, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ReadFileRef waited for the end of the file instead of the first newline")
	}
}
