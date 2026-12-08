// SPDX-License-Identifier: EPL-2.0

package lspcmd

import (
	"bytes"
	"context"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/quality-connected/sysml-v2-compiler/lsp"
	"github.com/quality-connected/sysml-v2-compiler/sysml"
)

// options are the options of the language server the command runs for an
// editor (cacheDir is where the standard library is written, or "" for the
// user cache directory): no limits, the model files under the editor's folders read from the
// disk, and the standard library written to a cache directory for the editor to
// open.
func options(cacheDir string) lsp.Options {
	return lsp.Options{
		MaxDocuments: -1, MaxBytes: -1, MaxInFlight: -1, Concurrency: -1,
		FailOnPanic:    false,
		ResolveTimeout: resolveBudget,
		Files:          diskFiles{maxFiles: maxFolderFiles, maxBytes: maxFolderBytes},
		LibraryURI:     (&libraryCache{dir: cacheDir}).uri,
	}
}

// The most an editor's folders may add to a session, all folders together.
// Every edit analyses all of it again, at about two seconds for each megabyte
// of a large workspace, and the files the client opens are analysed whatever
// these say.
const (
	maxFolderFiles = 2000
	maxFolderBytes = 8 << 20
)

// resolveBudget is how long one analysis may take before it is abandoned and
// the client is told.
const resolveBudget = time.Minute

// skippedDirs are directories of build output and dependencies, whose model
// files are copies. Directories whose names start with a dot are skipped too.
var skippedDirs = map[string]bool{"node_modules": true, "target": true, "build": true, "out": true, "dist": true}

// diskFiles reads the model files of the folders the editor names, up to a
// number of files and of bytes.
type diskFiles struct {
	log                *slog.Logger
	maxFiles, maxBytes int
}

func (d diskFiles) List(ctx context.Context, folders []string) []lsp.File {
	var out []lsp.File
	size, left := 0, 0
	for _, f := range folders {
		folder := uriToPath(f)
		filepath.WalkDir(folder, func(p string, e fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return filepath.SkipAll
			}
			if err != nil {
				return nil
			}
			if e.IsDir() {
				if p != folder && (strings.HasPrefix(e.Name(), ".") || skippedDirs[e.Name()]) {
					return filepath.SkipDir
				}
				return nil
			}
			if _, err := sysml.LanguageOf(p); err != nil {
				return nil
			}
			info, err := e.Info()
			if err != nil {
				return nil
			}
			if len(out) >= d.maxFiles || size+int(info.Size()) > d.maxBytes {
				left++
				return nil
			}
			if b, err := os.ReadFile(p); err == nil {
				out = append(out, lsp.File{URI: pathToURI(p), Text: string(b)})
				size += len(b)
			}
			return nil
		})
	}
	if left > 0 && d.log != nil {
		d.log.Warn("the workspace is too large to load whole: names declared only in the files left out will not resolve",
			"loaded", len(out), "leftOut", left, "maxFiles", d.maxFiles, "maxBytes", d.maxBytes)
	}
	return out
}

// Skip says whether a file is in a directory that reading the folders leaves out (build output, dependencies, hidden
// directories), so that a file that appears there while the server runs is left out too.
func (diskFiles) Skip(uri string, folders []string) bool {
	p := filepath.ToSlash(uriToPath(uri))
	for _, f := range folders {
		folder := strings.TrimSuffix(filepath.ToSlash(uriToPath(f)), "/")
		rel, ok := strings.CutPrefix(p, folder+"/")
		if !ok {
			continue
		}
		parts := strings.Split(rel, "/")
		for _, dir := range parts[:len(parts)-1] {
			if strings.HasPrefix(dir, ".") || skippedDirs[dir] {
				return true
			}
		}
	}
	return false
}

func (diskFiles) Read(_ context.Context, uri string) (string, bool) {
	b, err := os.ReadFile(uriToPath(uri))
	return string(b), err == nil
}

// libraryCache writes the standard library files an editor is sent to into a
// directory and gives their file URIs.
type libraryCache struct{ dir string }

func (c *libraryCache) uri(path string) string {
	text, ok := lsp.LibraryText(path)
	if !ok {
		return lsp.LibraryURI(path)
	}
	if c.dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			base = os.TempDir()
		}
		c.dir = filepath.Join(base, "sysml-v2-compiler", "library")
	}
	full := filepath.Join(c.dir, filepath.FromSlash(path))
	if existing, err := os.ReadFile(full); err != nil || !bytes.Equal(existing, []byte(text)) {
		if os.MkdirAll(filepath.Dir(full), 0o755) == nil {
			os.WriteFile(full, []byte(text), 0o444)
		}
	}
	return pathToURI(full)
}

// uriToPath turns a file URI into a file system path.
func uriToPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return uri
	}
	p := u.Path
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

// pathToURI turns a file system path into a file URI.
func pathToURI(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}
