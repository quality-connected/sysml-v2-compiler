// SPDX-License-Identifier: EPL-2.0

package lspcmd

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// exits records the exit a lifetime asks for.
func exits() (*lifetime, chan int) {
	c := make(chan int, 1)
	l := newLifetime(func(code int) { c <- code })
	l.grace, l.poll = 20*time.Millisecond, 10*time.Millisecond
	return l, c
}

func TestTheProcessEndsWhenItsInputEndsAndTheServerDoesNotReturn(t *testing.T) {
	l, exited := exits()
	io.ReadAll(l.input(strings.NewReader("x")))
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("no exit after the input ended")
	}
}

func TestAServerThatReturnsIsNotEnded(t *testing.T) {
	l, exited := exits()
	io.ReadAll(l.input(strings.NewReader("x")))
	l.finished()
	select {
	case <-exited:
		t.Fatal("exit although the server returned")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestTheProcessEndsWhenTheClientsProcessIsGone(t *testing.T) {
	child := exec.Command(os.Args[0], "-test.run=^$")
	if err := child.Run(); err != nil {
		t.Fatal(err)
	}
	l, exited := exits()
	l.watchProcess(child.Process.Pid) // it has ended and been waited for
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("no exit although the client's process is gone")
	}
}

func TestALiveClientProcessIsNotTakenForGone(t *testing.T) {
	l, exited := exits()
	defer l.finished()
	l.watchProcess(os.Getpid())
	select {
	case <-exited:
		t.Fatal("exit although the client is alive")
	case <-time.After(200 * time.Millisecond):
	}
}
