// SPDX-License-Identifier: EPL-2.0

package lspcmd

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/quality-connected/sysml-v2-compiler/lsp"
)

func frame(body string) string { return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body) }

func TestRunServesOverStandardInput(t *testing.T) {
	input := frame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":null,"capabilities":{}}}`) +
		frame(`{"jsonrpc":"2.0","id":2,"method":"shutdown"}`) +
		frame(`{"jsonrpc":"2.0","method":"exit"}`)
	var out, errs bytes.Buffer
	if status := Run("sysml-lsp", nil, strings.NewReader(input), &out, &errs); status != 0 || errs.Len() != 0 {
		t.Fatalf("status %d, stderr %q", status, errs.String())
	}
	for _, want := range []string{`"hoverProvider":true`, `"definitionProvider":true`, `"id":2`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %s:\n%s", want, out.String())
		}
	}
}

func TestRunPrintsTheVersionUnderItsName(t *testing.T) {
	var out, errs bytes.Buffer
	if status := Run("sysml-lsp", []string{"-version"}, strings.NewReader(""), &out, &errs); status != 0 {
		t.Fatalf("status %d, stderr %q", status, errs.String())
	}
	if !strings.HasPrefix(out.String(), "sysml-lsp ") {
		t.Errorf("version output %q", out.String())
	}
}

func TestRunRejectsAnUnknownFlag(t *testing.T) {
	var out, errs bytes.Buffer
	if status := Run("sysml-lsp", []string{"-nope"}, strings.NewReader(""), &out, &errs); status != 2 || !strings.Contains(errs.String(), "-nope") {
		t.Errorf("status %d, stderr %q", status, errs.String())
	}
}

func TestTheLibraryIsWrittenToTheCacheDirectoryGiven(t *testing.T) {
	dir := t.TempDir()
	uri := options(dir).LibraryURI("Systems Library/Parts.sysml")
	if !strings.HasPrefix(uri, "file://") {
		t.Fatalf("uri %q", uri)
	}
	if _, err := os.Stat(filepath.Join(dir, "Systems Library", "Parts.sysml")); err != nil {
		t.Errorf("the library file was not written: %v", err)
	}
}

func TestLSPServesOverTCP(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback:", err)
	}
	done := make(chan int, 1)
	go func() { done <- serveTCP(context.Background(), "sysml-lsp", l, lsp.NewHost(options("")), io.Discard) }()
	conn, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":null,"capabilities":{}}}`
	fmt.Fprintf(conn, "Content-Length: %d\r\n\r\n%s", len(body), body)
	conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	// the reply is framed: headers, a blank line, then Content-Length bytes,
	// which may arrive in separate reads
	r := bufio.NewReader(conn)
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("reading the reply's headers: %v", err)
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if v, ok := strings.CutPrefix(line, "Content-Length: "); ok {
			length, _ = strconv.Atoi(v)
		}
	}
	reply := make([]byte, max(length, 0))
	if _, err := io.ReadFull(r, reply); err != nil || !strings.Contains(string(reply), `"hoverProvider":true`) {
		t.Errorf("reply %q, %v", reply, err)
	}
	l.Close()
	if st := <-done; st != 0 {
		t.Errorf("serveTCP returned %d", st)
	}
}
