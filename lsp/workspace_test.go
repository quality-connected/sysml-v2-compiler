// SPDX-License-Identifier: EPL-2.0

package lsp

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"
)

// diskFiles is a disk that the test changes while the server reads it.
type diskFiles struct {
	mu    sync.Mutex
	files map[string]string
}

func disk(files map[string]string) *diskFiles { return &diskFiles{files: files} }

func (d *diskFiles) set(uri, text string) { d.mu.Lock(); d.files[uri] = text; d.mu.Unlock() }
func (d *diskFiles) remove(uri string)    { d.mu.Lock(); delete(d.files, uri); d.mu.Unlock() }

func (d *diskFiles) List(_ context.Context, _ []string) []File {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []File
	for k, v := range d.files {
		out = append(out, File{k, v})
	}
	return out
}

func (d *diskFiles) Read(_ context.Context, uri string) (string, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.files[uri]
	return v, ok
}

// workspaceClient starts a server whose folders hold the files, as the language server command does, and initializes it with
// the options (initializationOptions) and capabilities given.
func workspaceClient(t *testing.T, files Files, options, capabilities map[string]any) *client {
	t.Helper()
	return workspaceWith(t, Options{Debounce: 10 * time.Millisecond, Files: files}, options, capabilities)
}

func workspaceWith(t *testing.T, opts Options, options, capabilities map[string]any) *client {
	t.Helper()
	c := startWith(t, opts, nil)
	params := map[string]any{"rootUri": "file:///work", "capabilities": capabilities}
	if options != nil {
		params["initializationOptions"] = options
	}
	c.call("initialize", params)
	c.notify("initialized", map[string]any{})
	return c
}

func (c *client) watched(changes ...[2]any) {
	var list []map[string]any
	for _, ch := range changes {
		list = append(list, map[string]any{"uri": ch[0], "type": ch[1]})
	}
	c.notify("workspace/didChangeWatchedFiles", map[string]any{"changes": list})
}

const (
	created = 1
	changed = 2
	deleted = 3
)

// seen is how many documents the session holds, once every message sent before has been handled.
func (c *client) seen() int {
	c.t.Helper()
	c.call("workspace/symbol", map[string]any{"query": ""}) // answered after the notifications before it
	return c.srv.Stats().Documents
}

const (
	spec    = "file:///work/spec.sysml"
	config  = "file:///work/config.sysml"
	specSrc = "package Spec { private import Config::*; part e : Config::Engine; }"
)

// A file in the folders that the client never opens has its problems published.
func TestAFileOnDiskThatIsNeverOpenedHasItsDiagnosticsPublished(t *testing.T) {
	c := workspaceClient(t, disk(map[string]string{spec: "package Spec { part e : Nowhere::Engine; }"}), nil, map[string]any{})
	c.diagnostics(spec, some)
}

// A file created on disk, while the server runs, is read and its problems published.
func TestAFileCreatedOnDiskIsAnalysedWithoutBeingOpened(t *testing.T) {
	files := disk(map[string]string{config: "package Config { part def Engine; }"})
	c := workspaceClient(t, files, nil, map[string]any{})
	files.set(spec, "package Spec { part e : Config::Moter; }")
	c.watched([2]any{spec, created})
	c.diagnostics(spec, some)
}

// A file changed outside the editor is read again, and what depends on it is checked again: the problem appears on the file
// that uses what changed, which the client has not touched.
func TestAChangeOnDiskUpdatesTheFilesThatDependOnIt(t *testing.T) {
	files := disk(map[string]string{config: "package Config { part def Engine; }", spec: specSrc})
	c := workspaceClient(t, files, nil, map[string]any{})
	c.diagnostics(spec, none)
	files.set(config, "package Config { part def Moter; }")
	c.watched([2]any{config, changed})
	c.diagnostics(spec, some)
	files.set(config, "package Config { part def Engine; }")
	c.watched([2]any{config, changed})
	c.diagnostics(spec, none)
}

// A deleted file's diagnostics are cleared, and the files that used it are told.
func TestADeletedFilesDiagnosticsAreCleared(t *testing.T) {
	files := disk(map[string]string{config: "package Config { part def Engine; part e : Missing; }", spec: specSrc})
	c := workspaceClient(t, files, nil, map[string]any{})
	c.diagnostics(config, some)
	files.remove(config)
	c.watched([2]any{config, deleted})
	c.diagnostics(config, none)
	c.diagnostics(spec, some)
}

// What a folder held goes when the folder is deleted, if the client says only that.
func TestADeletedFolderTakesItsFilesWithIt(t *testing.T) {
	files := disk(map[string]string{"file:///work/sub/a.sysml": "package A { part e : Missing; }"})
	c := workspaceClient(t, files, nil, map[string]any{})
	c.diagnostics("file:///work/sub/a.sysml", some)
	files.remove("file:///work/sub/a.sysml")
	// a deletion of something that held no model files changes nothing
	c.watched([2]any{"file:///work/notes", deleted}, [2]any{"file:///work/notes.txt", deleted})
	if n := c.seen(); n != 1 {
		t.Errorf("documents after unrelated deletions: %d, want 1", n)
	}
	c.watched([2]any{"file:///work/sub", deleted})
	c.diagnostics("file:///work/sub/a.sysml", none)
}

// Paths the client excludes are not read, at the start or when they appear.
func TestExcludedPathsAreNotAnalysed(t *testing.T) {
	const kept = "file:///work/kept.sysml"
	files := disk(map[string]string{
		kept:                                "package Kept { part e : Missing; }",
		"file:///work/generated/a.sysml":    "package A { part e : Missing; }",
		"file:///work/deep/out/b.sysml":     "package B { part e : Missing; }",
		"file:///work/deep/notes.sysml.bak": "package C { }",
	})
	options := map[string]any{"diagnostics": map[string]any{"exclude": []string{"generated", "**/out", "**/*.{bak,tmp}"}}}
	c := workspaceClient(t, files, options, map[string]any{})
	c.diagnostics(kept, some)
	files.set("file:///work/generated/new.sysml", "package N { part e : Missing; }")
	files.set("file:///work/x/out/c.sysml", "package D { part e : Missing; }")
	c.watched([2]any{"file:///work/generated/new.sysml", created}, [2]any{"file:///work/x/out/c.sysml", created})
	if n := c.seen(); n != 1 {
		t.Errorf("the session holds %d documents, want 1 (the one that is not excluded)", n)
	}
}

// With the scope the client asks for, only open documents have diagnostics published.
func TestTheClientCanLimitTheDiagnosticsToOpenDocuments(t *testing.T) {
	const other = "file:///work/other.sysml"
	files := disk(map[string]string{spec: "package Spec { part e : Missing; }", other: "package Other { part e : Missing; }"})
	options := map[string]any{"diagnostics": map[string]any{"scope": "open"}}
	c := workspaceClient(t, files, options, map[string]any{})
	c.open(other, "package Other { part e : Missing; }")
	c.diagnostics(other, some)
	// the unopened file was in scope for names, but nothing was published for it
	for {
		select {
		case m := <-c.notes:
			var p publishDiagnosticsParams
			if m.Method == "textDocument/publishDiagnostics" && json.Unmarshal(m.Params, &p) == nil && p.URI == spec {
				t.Fatalf("diagnostics published for a file that is not open: %+v", p)
			}
			continue
		case <-time.After(300 * time.Millisecond):
		}
		break
	}
}

// What the editor holds for an open file is not replaced by what the disk holds, and closing it goes back to the disk.
func TestTheEditorsTextOfAnOpenFileWinsOverTheDisk(t *testing.T) {
	files := disk(map[string]string{config: "package Config { part def Engine; }", spec: specSrc})
	c := workspaceClient(t, files, nil, map[string]any{})
	c.diagnostics(spec, none)
	c.open(config, "package Config { part def Moter; }") // an unsaved edit
	c.diagnostics(spec, some)
	files.set(config, "package Config { part def Engine; part def Extra; }") // the disk changes meanwhile
	c.watched([2]any{config, changed})
	if n := c.seen(); n != 2 {
		t.Errorf("documents: %d", n)
	}
	c.notify("textDocument/didClose", map[string]any{"textDocument": map[string]any{"uri": config}})
	c.diagnostics(spec, none)
}

// A client that can watch files is asked to, for the model files, so that the changes it sees reach the server.
func TestAClientThatCanWatchFilesIsAskedTo(t *testing.T) {
	capabilities := map[string]any{"workspace": map[string]any{"didChangeWatchedFiles": map[string]any{"dynamicRegistration": true}}}
	c := workspaceWith(t, Options{Debounce: 10 * time.Millisecond, Files: disk(nil), Extension: &Extension{Watch: []string{".rc"}}}, nil, capabilities)
	deadline := time.After(10 * time.Second)
	for {
		select {
		case m := <-c.notes:
			if m.Method != "client/registerCapability" {
				continue
			}
			var p struct {
				Registrations []struct {
					Method          string `json:"method"`
					RegisterOptions struct {
						Watchers []struct {
							GlobPattern string `json:"globPattern"`
							Kind        int    `json:"kind"`
						} `json:"watchers"`
					} `json:"registerOptions"`
				} `json:"registrations"`
			}
			json.Unmarshal(m.Params, &p)
			if len(p.Registrations) != 1 || p.Registrations[0].Method != "workspace/didChangeWatchedFiles" {
				t.Fatalf("registration: %s", m.Params)
			}
			w := p.Registrations[0].RegisterOptions.Watchers
			// the model files; every deletion, for a directory that is deleted whole; the file the extension reads
			if len(w) != 3 || w[0].GlobPattern != "**/*.{sysml,kerml}" || w[1].GlobPattern != "**/*" || w[1].Kind != 4 || w[2].GlobPattern != "**/.rc" {
				t.Fatalf("watchers: %s", m.Params)
			}
			return
		case <-deadline:
			t.Fatal("the client was not asked to watch files")
		}
	}
}

// A program that reads a file of its own (a configuration) is told when it changes, and the problems it reports for that file
// are published, and cleared when they stop.
func TestAnExtensionIsToldWhenAFileItWatchesChanges(t *testing.T) {
	const rc = "file:///work/.rc"
	files := disk(map[string]string{spec: "package Spec { }"})
	var mu sync.Mutex
	broken := true
	ext := &Extension{Watch: []string{".rc"}, Diagnostics: func(ctx context.Context, docs []Document) map[string][]Diagnostic {
		mu.Lock()
		defer mu.Unlock()
		if len(WorkspaceFolders(ctx)) != 1 || WorkspaceFolders(ctx)[0] != "file:///work" {
			return nil
		}
		if broken {
			return map[string][]Diagnostic{rc: {{Message: "bad config", Severity: 1}}}
		}
		return nil
	}}
	c := workspaceWith(t, Options{Debounce: 10 * time.Millisecond, Files: files, Extension: ext}, nil, map[string]any{})
	c.diagnostics(rc, some)
	mu.Lock()
	broken = false
	mu.Unlock()
	c.watched([2]any{rc, changed})
	c.diagnostics(rc, none)
}

// The diagnostics a program adds to an open document stay when the document is published again with no change of its own: a
// change to a file the program watches makes the server publish again, and what the editor holds must still be the compiler's
// and the program's together.
func TestAnExtensionsDiagnosticsOfAnOpenDocumentSurviveAPublicationWithNoChange(t *testing.T) {
	const rc = "file:///work/.rc"
	files := disk(map[string]string{})
	ext := &Extension{Watch: []string{".rc"}, Diagnostics: func(ctx context.Context, docs []Document) map[string][]Diagnostic {
		return map[string][]Diagnostic{spec: {{Message: "from the program", Severity: 2}}}
	}}
	c := workspaceWith(t, Options{Debounce: 10 * time.Millisecond, Files: files, Extension: ext}, nil, map[string]any{})
	c.open(spec, "package Spec { }")
	both := func(d []Diagnostic) bool { return len(d) == 1 && d[0].Message == "from the program" }
	c.diagnostics(spec, both)
	for i := 0; i < 3; i++ {
		c.watched([2]any{rc, changed})
		// what the client is last sent for the document is what it shows: the compiler's alone (none), then both again
		last := c.lastPublication(spec, 300*time.Millisecond)
		if !both(last) {
			t.Fatalf("after the file the program watches changed (%d), the client holds %+v", i+1, last)
		}
	}
}

// lastPublication is what the client holds for a document once nothing more arrives for a while.
func (c *client) lastPublication(uri string, quiet time.Duration) []Diagnostic {
	c.t.Helper()
	var last []Diagnostic
	seen := false
	deadline := time.After(20 * time.Second)
	for {
		select {
		case m := <-c.notes:
			if m.Method != "textDocument/publishDiagnostics" {
				continue
			}
			var p publishDiagnosticsParams
			json.Unmarshal(m.Params, &p)
			if p.URI == uri {
				last, seen = p.Diagnostics, true
			}
		case <-time.After(quiet):
			if seen {
				return last
			}
		case <-deadline:
			c.t.Fatalf("nothing published for %s", uri)
		}
	}
}

func TestExcludePatterns(t *testing.T) {
	for _, c := range []struct {
		pattern, path string
		want          bool
	}{
		{"**/node_modules", "a/node_modules/x.sysml", true},
		{"**/node_modules", "node_modules/x.sysml", true},
		{"generated", "generated/a.sysml", true},
		{"generated", "src/generated/a.sysml", false},
		{"**/*.bak", "a/b.bak", true},
		{"**/*.{bak,tmp}", "a/b.tmp", true},
		{"**/*.{bak,tmp}", "a/b.sysml", false},
		{"a/**/c.sysml", "a/b/d/c.sysml", true},
		{"a/**/c.sysml", "a/c.sysml", true},
		{"a?.sysml", "ab.sysml", true},
		{"a?.sysml", "a.sysml", false},
	} {
		if got := globMatches(c.pattern, c.path); got != c.want {
			t.Errorf("globMatches(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}
