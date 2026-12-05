//go:build unix

package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The safeguard: a transcript that is no regular file is not opened. A pipe
// nobody writes to would keep the mirror waiting until its time is up.
func TestATranscriptThatIsNoRegularFileIsNotOpened(t *testing.T) {
	e := withAMirror(t)
	pipe := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Skip("no pipe can be made here: " + err.Error())
	}
	// Whoever opened the pipe to read is let go at the end.
	t.Cleanup(func() {
		if writer, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			writer.Close()
		}
	})

	input := stopInputWithoutText(coordinatingSession, pipe)
	r := e.runWith(func(a *app) { a.mirrorWait = 300 * time.Millisecond }, input, "boards", "console", "mirror", "--json")
	if r.code != ExitOK || !strings.Contains(r.stdout, "without a text") {
		t.Errorf("it exits %d and prints %s", r.code, r.stdout)
	}
}

// The safeguard: a text goes out only once its identifier is written down.
// Sent without it, a text whose answer got lost would stand in the console
// twice.
func TestNothingIsSentWhereTheIdentifierCannotBeWrittenDown(t *testing.T) {
	e := withAMirror(t)
	dir := filepath.Dir(e.vars["MINKA_CONFIG"])
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if probe, err := os.CreateTemp(dir, "probe"); err == nil {
		probe.Close()
		t.Skip("whoever runs the tests writes into a directory that takes no writes")
	}

	data := e.mirror(stopInput(coordinatingSession, "Done.", nil))
	boards := boardsOfAMirror(data)
	if data["mirrored"] != false || len(boards) != 1 || !strings.Contains(boards[0]["reason"].(string), "nothing was sent") {
		t.Errorf("data %v", data)
	}
	if writes := e.consoleWrites(); len(writes) != 0 {
		t.Errorf("%d entries were sent", len(writes))
	}
}

// An entry stands whether or not this machine could note that the session
// wrote it: notes that cannot be written are a notice of the write.
func TestAMarkThatCannotBeWrittenIsANoticeOfTheWrite(t *testing.T) {
	e := withAMirror(t)
	dir := filepath.Dir(e.vars["MINKA_CONFIG"])
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if probe, err := os.CreateTemp(dir, "probe"); err == nil {
		probe.Close()
		t.Skip("whoever runs the tests writes into a directory that takes no writes")
	}

	env := e.writeInSession(coordinatingSession, "A question.", "--kind", "question")
	if !env.OK || !strings.Contains(env.Notice, "the entry stands") {
		t.Errorf("the write says %q", env.Notice)
	}
	if len(e.entriesOfTheConsole()) != 1 {
		t.Error("the entry was not written")
	}
}

// startsAndNeverEnds is an input that says when somebody began to read it,
// and then never ends.
type startsAndNeverEnds struct {
	began chan struct{}
	never io.Reader
}

func (s *startsAndNeverEnds) Read(p []byte) (int, error) {
	select {
	case <-s.began:
	default:
		close(s.began)
	}
	return s.never.Read(p)
}

// The safeguard: the signal to quit ends a mirror that waits with exit 0 and
// without a word. Left to the runtime it ends the process with exit 2 and
// every goroutine on stderr, which Claude Code takes as the hook's reason
// not to end the turn.
func TestTheSignalToQuitEndsTheMirrorWithoutAWord(t *testing.T) {
	e := withAMirror(t)
	never, hold := io.Pipe()
	t.Cleanup(func() { hold.Close() })
	input := &startsAndNeverEnds{began: make(chan struct{}), never: never}

	ended := make(chan result, 1)
	go func() {
		ended <- e.runWith(func(a *app) { a.stdin, a.mirrorWait = input, time.Minute }, "", "boards", "console", "mirror")
	}()
	select {
	case <-input.began:
	case <-time.After(30 * time.Second):
		t.Fatal("the mirror never began to read its input")
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-ended:
		if r.code != ExitOK || r.stdout != "" || r.stderr != "" {
			t.Errorf("it exits %d and prints %q and %q", r.code, r.stdout, r.stderr)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the mirror went on waiting after the signal to quit")
	}
}
