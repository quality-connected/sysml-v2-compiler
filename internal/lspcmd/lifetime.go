// SPDX-License-Identifier: EPL-2.0

package lspcmd

import (
	"errors"
	"io"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// A server that an editor started must not outlive it. It ends its session when
// its input ends, which waits for the work in progress to notice; and in case
// that work does not, or the input stays open after the editor has gone, the
// process is ended after a short grace period.

// lifetime ends the process once the client is known to be gone.
type lifetime struct {
	grace time.Duration
	poll  time.Duration
	exit  func(int)

	gone  sync.Once
	watch sync.Once
	done  chan struct{} // closed when the server has returned by itself
}

func newLifetime(exit func(int)) *lifetime {
	return &lifetime{grace: 3 * time.Second, poll: 2 * time.Second, exit: exit, done: make(chan struct{})}
}

// finished says that the server returned, so nothing needs ending.
func (l *lifetime) finished() { close(l.done) }

// clientGone starts the grace period, after which the process exits unless the
// server has returned.
func (l *lifetime) clientGone() {
	l.gone.Do(func() {
		go func() {
			select {
			case <-l.done:
			case <-time.After(l.grace):
				l.exit(1)
			}
		}()
	})
}

// input is in, noting when it ends.
func (l *lifetime) input(in io.Reader) io.Reader { return &endingReader{in, l} }

type endingReader struct {
	in io.Reader
	l  *lifetime
}

func (r *endingReader) Read(p []byte) (int, error) {
	n, err := r.in.Read(p)
	if err != nil {
		r.l.clientGone()
	}
	return n, err
}

// watchProcess waits for the client's process to disappear.
func (l *lifetime) watchProcess(pid int) {
	l.watch.Do(func() {
		go func() {
			tick := time.NewTicker(l.poll)
			defer tick.Stop()
			for {
				select {
				case <-l.done:
					return
				case <-tick.C:
					if !processAlive(pid) {
						l.clientGone()
						return
					}
				}
			}
		}()
	})
}

// processAlive reports whether there is a process with an ID.
func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false // on Windows, where finding a process opens it
	}
	if runtime.GOOS == "windows" {
		p.Release()
		return true
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, os.ErrPermission)
}
