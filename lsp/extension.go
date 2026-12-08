// SPDX-License-Identifier: EPL-2.0

package lsp

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/quality-connected/sysml-v2-compiler/sysml"
)

// An Extension adds a program's own requests and diagnostics to the server.
//
// Its functions are given the text of the session's documents as they were when
// called, not the server's model of them: one that needs a model builds its own
// with sysml.NewWorkspace, and is free to change it. Each call holds one of the
// host's compute slots, and should return soon after its context ends.
type Extension struct {
	// Requests answers requests by method name. A method the server answers
	// itself is not passed on. The result is sent as JSON.
	Requests map[string]func(ctx context.Context, docs []Document, params json.RawMessage) (any, error)

	// Diagnostics gives further problems by document URI, for the documents
	// the client has open. The server publishes its own diagnostics first,
	// then publishes again, with these after them, for each document that has
	// any, so they come and go briefly as documents change. Its context ends
	// when a document changes, and after Options.ResolveTimeout; nothing more
	// is then published.
	Diagnostics func(ctx context.Context, docs []Document) map[string][]Diagnostic

	// Watch names files, by base name (".sysmlrc"), that the program reads itself and that are not model files. The server asks
	// the client to tell it when one is created, changed or deleted, and then calls Diagnostics again, so what the program
	// reads from them is read again. Diagnostics may return problems for such a file's URI too (a document that is not one of
	// the session's): they are published, and cleared once Diagnostics stops returning them.
	Watch []string
}

type foldersKey struct{}

// WorkspaceFolders are the client's folders, as URIs, for a function of an Extension that is called with ctx: where a file it
// looks for upward, such as a configuration, stops being looked for.
func WorkspaceFolders(ctx context.Context) []string {
	f, _ := ctx.Value(foldersKey{}).([]string)
	return f
}

// WithWorkspaceFolders is a context that WorkspaceFolders answers with the folders given, for calling an Extension's functions
// outside a session, as a test does.
func WithWorkspaceFolders(ctx context.Context, folders []string) context.Context {
	return context.WithValue(ctx, foldersKey{}, folders)
}

// MatchGlob reports whether a slash-separated path, relative to a folder, matches a pattern of the editor's files.exclude kind:
// ** for any directories, * and ? within a name, {a,b} for alternatives. A pattern that matches a directory matches what is in it.
func MatchGlob(pattern, path string) bool { return globMatches(pattern, path) }

// A Document is one of a session's documents.
type Document struct {
	URI      string
	Text     string
	Language sysml.Language
	// Open is set for a document the client has open, ReadOnly for one the
	// program set with SetDocument.
	Open     bool
	ReadOnly bool
	// Published is set for a document whose diagnostics the server publishes: those the client has open and, unless it asked for
	// the open ones alone, the model files of its folders.
	Published bool
}

// RangeOf is the range of a span in a document's text, as the protocol counts
// positions: lines and UTF-16 code units from zero.
func RangeOf(text string, span sysml.Span) Range {
	return (&document{text: text}).rng(span)
}

// snapshot copies the session's documents, ordered by URI, and says which
// generation of them it is.
func (s *Session) snapshot() ([]Document, uint64) {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	out := make([]Document, 0, len(s.docs))
	for _, d := range s.docs {
		out = append(out, Document{URI: d.uri, Text: d.text, Language: d.lang, Open: d.open, ReadOnly: d.pinned,
			Published: !d.pinned && (d.open || d.disk && s.workspaceScope())})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].URI < out[j].URI })
	return out, s.gens
}

// extend calls fn with one of the host's compute slots, within the time an
// analysis may take.
func (s *Session) extend(ctx context.Context, fn func(context.Context)) error {
	ctx = context.WithValue(ctx, foldersKey{}, s.folders)
	if d := s.h.opts.ResolveTimeout; d > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}
	if err := s.h.acquire(ctx); err != nil {
		return err
	}
	defer s.h.release()
	fn(ctx)
	return ctx.Err()
}

func (s *Session) isDocument(uri string) bool {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	return s.docs[canonical(uri)] != nil
}

// addExtensionDiagnostics returns the diagnostics just published, each with the
// extension's own appended (the compiler's alone for a document it has none for,
// which the caller sends if the extension's were sent before). It returns none if
// the documents changed meanwhile.
func (s *Session) addExtensionDiagnostics(out []publishDiagnosticsParams) []publishDiagnosticsParams {
	e := s.h.opts.Extension
	s.pmu.Lock()
	hadSide := len(s.side) > 0
	s.pmu.Unlock()
	if e == nil || e.Diagnostics == nil || len(out) == 0 && !hadSide {
		return nil
	}
	docs, gen := s.snapshot()
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	s.cmu.Lock()
	s.cancelExtension = cancel
	s.cmu.Unlock()
	var extra map[string][]Diagnostic
	var err error
	s.safely("extension diagnostics", func() {
		err = s.extend(ctx, func(c context.Context) { extra = e.Diagnostics(c, docs) })
	})
	s.dmu.Lock()
	stale := s.closed || s.gens != gen
	s.dmu.Unlock()
	if stale || err != nil {
		return nil
	}
	var more []publishDiagnosticsParams
	published := map[string]bool{}
	for _, p := range out {
		published[p.URI] = true
		p.Diagnostics = append(append([]Diagnostic{}, p.Diagnostics...), extra[p.URI]...)
		more = append(more, p)
	}
	// problems for files that are not documents (a configuration), and the clearing of those that are gone
	side := map[string]bool{}
	for uri, d := range extra {
		if !published[uri] && !s.isDocument(uri) && len(d) > 0 {
			side[uri] = true
			more = append(more, publishDiagnosticsParams{uri, d})
		}
	}
	s.pmu.Lock()
	for uri := range s.side {
		if !side[uri] {
			more = append(more, publishDiagnosticsParams{uri, []Diagnostic{}})
		}
	}
	s.side = side
	s.pmu.Unlock()
	return more
}
