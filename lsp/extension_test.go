// SPDX-License-Identifier: EPL-2.0

package lsp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/quality-connected/sysml-v2-compiler/sysml"
)

func TestExtensionAnswersItsRequestsWithTheDocumentsText(t *testing.T) {
	ext := &Extension{Requests: map[string]func(context.Context, []Document, json.RawMessage) (any, error){
		"test/documents": func(_ context.Context, docs []Document, _ json.RawMessage) (any, error) { return docs, nil },
	}}
	c := startWith(t, Options{Debounce: 10 * time.Millisecond, Extension: ext}, nil)
	c.call("initialize", map[string]any{})
	c.open("file:///a.sysml", "package A;")
	var docs []Document
	if err := json.Unmarshal(c.call("test/documents", map[string]any{}), &docs); err != nil {
		t.Fatal(err)
	}
	want := Document{URI: "file:///a.sysml", Text: "package A;", Language: sysml.SysML, Open: true, Published: true}
	if len(docs) != 1 || docs[0] != want {
		t.Errorf("documents = %+v, want %+v", docs, want)
	}
}

func TestExtensionDiagnosticsArePublishedWithTheServersOwn(t *testing.T) {
	ext := &Extension{Diagnostics: func(_ context.Context, docs []Document) map[string][]Diagnostic {
		out := map[string][]Diagnostic{}
		for _, d := range docs {
			out[d.URI] = []Diagnostic{{Severity: 2, Source: "test", Message: "extra"}}
		}
		return out
	}}
	c := startWith(t, Options{Debounce: 10 * time.Millisecond, Extension: ext}, nil)
	c.call("initialize", map[string]any{})
	c.open("file:///a.sysml", "package A { part p : Missing; }")
	got := c.diagnostics("file:///a.sysml", func(d []Diagnostic) bool { return len(d) > 1 })
	var sources []string
	for _, d := range got {
		sources = append(sources, d.Source)
	}
	if strings.Join(sources, " ") != "sysml test" {
		t.Errorf("sources = %v, want the server's then the extension's", sources)
	}
}

func TestTheServersDiagnosticsDoNotWaitForTheExtensions(t *testing.T) {
	release := make(chan struct{})
	ext := &Extension{Diagnostics: func(context.Context, []Document) map[string][]Diagnostic {
		<-release
		return map[string][]Diagnostic{"file:///a.sysml": {{Severity: 2, Source: "test", Message: "extra"}}}
	}}
	c := startWith(t, Options{Debounce: 10 * time.Millisecond, Extension: ext}, nil)
	c.call("initialize", map[string]any{})
	c.open("file:///a.sysml", "package A { part p : Missing; }")
	got := c.diagnostics("file:///a.sysml", func(d []Diagnostic) bool { return len(d) > 0 })
	close(release)
	if len(got) != 1 || got[0].Source != "sysml" {
		t.Errorf("diagnostics before the extension answered = %+v", got)
	}
	c.diagnostics("file:///a.sysml", func(d []Diagnostic) bool { return len(d) == 2 })
}

func TestAPanickingExtensionLeavesTheServersDiagnostics(t *testing.T) {
	ext := &Extension{Diagnostics: func(context.Context, []Document) map[string][]Diagnostic { panic("boom") }}
	c := startWith(t, Options{Debounce: 10 * time.Millisecond, Extension: ext}, nil)
	c.call("initialize", map[string]any{})
	c.open("file:///a.sysml", "package A { part p : Missing; }")
	got := c.diagnostics("file:///a.sysml", func(d []Diagnostic) bool { return len(d) > 0 })
	if len(got) != 1 || got[0].Source != "sysml" {
		t.Errorf("diagnostics = %+v", got)
	}
}

func TestRangeOfCountsUTF16(t *testing.T) {
	// the emoji is four bytes and two UTF-16 units
	got := RangeOf("a\n😀b", sysml.Span{Start: sysml.Pos{Offset: 6}, End: sysml.Pos{Offset: 7}})
	want := Range{Position{1, 2}, Position{1, 3}}
	if got != want {
		t.Errorf("RangeOf = %+v, want %+v", got, want)
	}
}
