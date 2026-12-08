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
	"sync"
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

func TestVirtualLibraryAddressesAreSentForGoToDefinition(t *testing.T) {
	dir := t.TempDir()
	const text = "package Garage {\n    part car : Parts::Part;\n}\n"
	model := filepath.Join(dir, "garage.sysml")
	if err := os.WriteFile(model, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	uri := "file://" + filepath.ToSlash(model)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan int, 1)
	go func() {
		done <- Run("sysml-lsp", []string{"-virtual-library"}, inR, outW, io.Discard)
		outW.Close()
	}()
	io.WriteString(inW, frame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":null,"capabilities":{}}}`)+
		frame(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"`+uri+`","languageId":"sysml","version":1,"text":"package Garage {\n    part car : Parts::Part;\n}\n"}}}`)+
		frame(`{"jsonrpc":"2.0","id":2,"method":"textDocument/definition","params":{"textDocument":{"uri":"`+uri+`"},"position":{"line":1,"character":23}}}`))
	r := bufio.NewReader(outR)
	var reply string
	for reply == "" {
		length := 0
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				t.Fatalf("reading: %v", err)
			}
			if line = strings.TrimRight(line, "\r\n"); line == "" {
				break
			}
			if v, ok := strings.CutPrefix(line, "Content-Length: "); ok {
				length, _ = strconv.Atoi(v)
			}
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(r, body); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), `"id":2`) {
			reply = string(body)
		}
	}
	io.WriteString(inW, frame(`{"jsonrpc":"2.0","id":3,"method":"shutdown"}`)+frame(`{"jsonrpc":"2.0","method":"exit"}`))
	go io.Copy(io.Discard, r)
	if status := <-done; status != 0 {
		t.Errorf("status %d", status)
	}
	if !strings.Contains(reply, `"uri":"sysml-library:///Systems%20Library/Parts.sysml"`) {
		t.Errorf("no sysml-library URI in the definition reply: %s", reply)
	}
}

// The command reads the model files of the editor's folders, and publishes their problems without the editor opening them.
func TestTheProblemsOfFilesTheEditorNeverOpenedArePublished(t *testing.T) {
	dir := t.TempDir()
	writeModel(t, dir, "ok.sysml", 0)
	if err := os.WriteFile(filepath.Join(dir, "bad.sysml"), []byte("package Bad { part e : Nowhere::Engine; }"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "node_modules", "copy.sysml"), []byte("package Copy { part e : Nowhere::Engine; }"), 0o644); err != nil {
		t.Fatal(err)
	}
	folder := pathToURI(dir)
	input := frame(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"rootUri":%q,"capabilities":{}}}`, folder)) +
		frame(`{"jsonrpc":"2.0","method":"initialized","params":{}}`)
	pr, pw := io.Pipe()
	var out lockedBuffer
	done := make(chan int, 1)
	go func() { done <- Run("sysml-lsp", nil, pr, &out, io.Discard) }()
	io.WriteString(pw, input)
	bad := pathToURI(filepath.Join(dir, "bad.sysml"))
	deadline := time.Now().Add(30 * time.Second)
	for !strings.Contains(out.String(), `"uri":`+strconv.Quote(bad)+`,"diagnostics":[{`) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	io.WriteString(pw, frame(`{"jsonrpc":"2.0","id":2,"method":"shutdown"}`)+frame(`{"jsonrpc":"2.0","method":"exit"}`))
	<-done
	if !strings.Contains(out.String(), `"uri":`+strconv.Quote(bad)+`,"diagnostics":[{`) {
		t.Fatalf("no problems published for the file that was not opened:\n%s", out.String())
	}
	if strings.Contains(out.String(), "node_modules") {
		t.Errorf("something was published for build output:\n%s", out.String())
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *lockedBuffer) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }
