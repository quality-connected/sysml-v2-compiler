// SPDX-License-Identifier: EPL-2.0

// Package lspcmd is the language server as a command: what sysmlc lsp and
// sysml-lsp run. It serves the Language Server Protocol on standard input and
// output, or on a TCP address, reading model files from the disk.
package lspcmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"runtime/debug"

	"github.com/quality-connected/sysml-v2-compiler/lsp"
)

// Run serves until the editor exits or the process is interrupted, and returns
// the exit status: 0, 1 for a failure while serving, 2 for a usage or I/O
// error. name is how the command is called in flag errors and messages, such as
// "sysml-lsp" or "sysmlc lsp". args are the flags: -listen, -library-cache,
// -virtual-library and -version. Each of configure may change the server's
// options.
func Run(name string, args []string, in io.Reader, stdout, stderr io.Writer, configure ...func(*lsp.Options)) int {
	fl := flag.NewFlagSet(name, flag.ContinueOnError)
	fl.SetOutput(stderr)
	listen := fl.String("listen", "", "serve on a TCP address such as 127.0.0.1:2087 instead of standard input and output")
	cache := fl.String("library-cache", "", "directory to write the standard library files to (default: the user cache directory)")
	virtual := fl.Bool("virtual-library", false, "send standard library files as sysml-library: URIs, which the client reads with the sysml/libraryFile request, instead of writing them to a cache directory")
	showVersion := fl.Bool("version", false, "print the version and exit")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, name, version())
		return 0
	}
	opts := options(*cache)
	if *virtual {
		opts.LibraryURI = nil // lsp.LibraryURI: sysml-library:///<path>
	}
	opts.Logger = slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	opts.Files = diskFiles{log: opts.Logger, maxFiles: maxFolderFiles, maxBytes: maxFolderBytes}
	// Over standard input and output there is one client, and the process ends
	// with it. A server on a TCP address outlives its connections.
	life := newLifetime(os.Exit)
	defer life.finished()
	if *listen == "" {
		opts.ClientProcess = life.watchProcess
	}
	for _, f := range configure {
		f(&opts)
	}
	host := lsp.NewHost(opts)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *listen != "" {
		l, err := net.Listen("tcp", *listen)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", name, err)
			return 2
		}
		fmt.Fprintf(stderr, "%s: listening on %s\n", name, l.Addr())
		return serveTCP(ctx, name, l, host, stderr)
	}
	if err := host.Serve(ctx, struct {
		io.Reader
		io.Writer
	}{life.input(in), stdout}); err != nil && ctx.Err() == nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return 1
	}
	return 0
}

// serveTCP serves each connection to a listener with a session of its own on
// one host, until the listener is closed.
func serveTCP(ctx context.Context, name string, l net.Listener, host *lsp.Host, stderr io.Writer) int {
	go func() { <-ctx.Done(); l.Close() }()
	for {
		conn, err := l.Accept()
		if err != nil {
			return 0
		}
		go func() {
			defer conn.Close()
			if err := host.Serve(ctx, conn); err != nil && ctx.Err() == nil {
				fmt.Fprintf(stderr, "%s: %v\n", name, err)
			}
		}()
	}
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "(development build)"
}
