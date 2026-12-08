// SPDX-License-Identifier: EPL-2.0

package lsp

import (
	"context"
	"encoding/json"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/quality-connected/sysml-v2-compiler/sysml"
)

// Scopes of the diagnostics a session publishes: those of every model file in the client's folders, or of the documents the
// client has open.
const (
	scopeWorkspace = "workspace"
	scopeOpen      = "open"
)

// clientOptions are the settings a client may send in initializationOptions:
//
//	{"diagnostics": {"scope": "workspace" | "open", "exclude": ["**/generated", "**/*.bak"]}}
//
// The scope is "workspace" by default when the host gave the server Files (the files of the client's folders are then in
// scope, so their problems are the workspace's), and "open" otherwise. The exclude patterns are those of the editor's
// files.exclude: relative to a workspace folder, with ** for any directories, * and ? within a name, and {a,b}.
type clientOptions struct {
	Diagnostics struct {
		Scope   string   `json:"scope"`
		Exclude []string `json:"exclude"`
	} `json:"diagnostics"`
}

// Skipper may be implemented by Files to say that a file under the folders is one the server leaves out, such as build
// output, so that a file created or changed there is left out as it was when the folders were first read.
type Skipper interface {
	Skip(uri string, folders []string) bool
}

// workspaceScope reports whether the diagnostics of the files loaded from the client's folders are published.
func (s *Session) workspaceScope() bool {
	return s.scope == scopeWorkspace
}

// excluded reports whether a file is left out of the workspace: by the client's patterns or by the host's Files.
func (s *Session) excluded(uri string) bool {
	path := uriPath(uri)
	for _, folder := range s.folders {
		rel, ok := relativeTo(uriPath(folder), path)
		if !ok {
			continue
		}
		for _, pattern := range s.exclude {
			if globMatches(pattern, rel) {
				return true
			}
		}
	}
	if sk, ok := s.h.opts.Files.(Skipper); ok && sk.Skip(uri, s.folders) {
		return true
	}
	return false
}

func uriPath(uri string) string {
	if u, err := url.Parse(uri); err == nil && u.Scheme == "file" {
		return u.Path
	}
	return uri
}

// relativeTo is the path under a folder, in slashes.
func relativeTo(folder, path string) (string, bool) {
	folder = strings.TrimSuffix(folder, "/")
	if strings.HasPrefix(path, folder+"/") {
		return path[len(folder)+1:], true
	}
	return "", false
}

// globMatches reports whether a path (or a directory above it) matches a pattern of the editor's files.exclude kind.
func globMatches(pattern, path string) bool {
	segments := strings.Split(path, "/")
	for i := 1; i <= len(segments); i++ {
		if globSegments(strings.Split(pattern, "/"), segments[:i]) {
			return true
		}
	}
	return false
}

func globSegments(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(path); i++ {
			if globSegments(pattern[1:], path[i:]) {
				return true
			}
		}
		return false
	}
	if len(path) == 0 {
		return false
	}
	return globName(pattern[0], path[0]) && globSegments(pattern[1:], path[1:])
}

// globName matches one name against a pattern with * ? and {a,b}.
func globName(pattern, name string) bool {
	if i := strings.IndexByte(pattern, '{'); i >= 0 {
		if j := strings.IndexByte(pattern[i:], '}'); j > 0 {
			for _, alt := range strings.Split(pattern[i+1:i+j], ",") {
				if globName(pattern[:i]+alt+pattern[i+j+1:], name) {
					return true
				}
			}
			return false
		}
	}
	if pattern == "" {
		return name == ""
	}
	switch pattern[0] {
	case '*':
		for i := 0; i <= len(name); i++ {
			if globName(pattern[1:], name[i:]) {
				return true
			}
		}
		return false
	case '?':
		return name != "" && globName(pattern[1:], name[1:])
	}
	return name != "" && name[0] == pattern[0] && globName(pattern[1:], name[1:])
}

// register asks the client, if it can, to tell the server of the model files created, changed or deleted in its folders
// (workspace/didChangeWatchedFiles), so that files changed outside the editor are read again.
func (s *Session) register() {
	if !s.watchable || s.h.opts.Files == nil {
		return
	}
	watchers := []any{
		map[string]any{"globPattern": "**/*.{sysml,kerml}"},
		// a deleted directory is one event for the directory, which the pattern above does not match: every deletion is asked
		// for (kind 4), and the server takes those under a directory that held model files
		map[string]any{"globPattern": "**/*", "kind": 4},
	}
	if e := s.h.opts.Extension; e != nil {
		for _, name := range e.Watch {
			watchers = append(watchers, map[string]any{"globPattern": "**/" + name})
		}
	}
	s.write(&message{
		ID:     json.RawMessage(`"sysml-watch"`),
		Method: "client/registerCapability",
		Params: mustMarshal(map[string]any{"registrations": []any{map[string]any{
			"id":              "sysml-watch",
			"method":          "workspace/didChangeWatchedFiles",
			"registerOptions": map[string]any{"watchers": watchers},
		}}}),
	})
}

func mustMarshal(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// didChangeWatchedFiles reads again the files that changed on disk. A document the client has open keeps the editor's text,
// and a file the client's folders do not hold, or one that is excluded, is not taken.
func (s *Session) didChangeWatchedFiles(ctx context.Context, raw json.RawMessage) {
	var p struct {
		Changes []struct {
			URI  string `json:"uri"`
			Type int    `json:"type"` // 1 created, 2 changed, 3 deleted
		} `json:"changes"`
	}
	files := s.h.opts.Files
	if files == nil || json.Unmarshal(raw, &p) != nil {
		return
	}
	var cleared []string
	changed := false
	var dirs map[string]bool // the directories that hold documents, made when a deletion needs them
	for _, c := range p.Changes {
		if _, lib := s.h.libraryPathOf(c.URI); lib {
			continue
		}
		key := canonical(c.URI)
		if e := s.h.opts.Extension; e != nil && slices.Contains(e.Watch, path.Base(uriPath(c.URI))) {
			changed = true // something the program reads has changed: its diagnostics are made again
			continue
		}
		_, modelErr := sysml.LanguageOf(uriPath(c.URI))
		isModel := modelErr == nil
		var text string
		var ok bool
		if c.Type != 3 {
			if !isModel || s.excluded(c.URI) {
				continue // a directory, or a file that is not a model
			}
			text, ok = files.Read(ctx, c.URI)
		}
		s.dmu.Lock()
		if s.closed {
			s.dmu.Unlock()
			return
		}
		if ok {
			if d := s.docs[key]; (d == nil || !d.open && !d.pinned) && s.fits(key, len(text)) == nil {
				s.store(&source{key: key, uri: c.URI, text: text, lang: languageOf(c.URI, ""), disk: true})
				changed = true
			}
		} else {
			// deleted, or no longer readable: the file, or the files under a folder that was deleted
			if !isModel {
				if dirs == nil {
					dirs = map[string]bool{}
					for k := range s.docs {
						for i := strings.LastIndexByte(k, '/'); i > 0; i = strings.LastIndexByte(k[:i], '/') {
							dirs[k[:i]] = true
						}
					}
				}
				if !dirs[key] {
					s.dmu.Unlock()
					continue // not a directory that held a document
				}
			}
			dir := key + "/"
			for k, d := range s.docs {
				if (k == key || strings.HasPrefix(k, dir)) && !d.open && !d.pinned {
					cleared = append(cleared, d.uri)
					s.dropLocked(k)
					changed = true
				}
			}
		}
		s.dmu.Unlock()
	}
	if !changed {
		return
	}
	for _, uri := range cleared {
		s.forget(uri)
		s.notify("textDocument/publishDiagnostics", publishDiagnosticsParams{uri, []Diagnostic{}})
	}
	s.dmu.Lock()
	s.scheduleLocked()
	s.dmu.Unlock()
	s.interrupt()
}

// forget drops what is remembered of what was published for a document, so that the next publication of it is sent.
func (s *Session) forget(uri string) {
	s.pmu.Lock()
	delete(s.sent, canonical(uri))
	delete(s.sentBase, canonical(uri))
	s.pmu.Unlock()
}

// baseChanged reports whether the compiler's own diagnostics for a document are other than those last sent.
func (s *Session) baseChanged(uri string, diags []Diagnostic) bool {
	b, _ := json.Marshal(diags)
	s.pmu.Lock()
	defer s.pmu.Unlock()
	return s.sentBase[canonical(uri)] != string(b)
}

// sentBaseOf records that the compiler's own diagnostics were published for a document: that is then all the client holds for
// it, whatever the program had added.
func (s *Session) sentBaseOf(uri string, diags []Diagnostic) {
	b, _ := json.Marshal(diags)
	key := canonical(uri)
	s.pmu.Lock()
	s.sentBase[key], s.sent[key] = string(b), string(b)
	s.pmu.Unlock()
}

// finalChanged reports, and remembers, whether the diagnostics with the program's added are other than what the client holds.
func (s *Session) finalChanged(uri string, diags []Diagnostic) bool {
	b, _ := json.Marshal(diags)
	key := canonical(uri)
	s.pmu.Lock()
	defer s.pmu.Unlock()
	if s.sent[key] == string(b) {
		return false
	}
	s.sent[key] = string(b)
	return true
}
