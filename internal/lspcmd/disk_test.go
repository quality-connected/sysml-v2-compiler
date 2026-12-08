// SPDX-License-Identifier: EPL-2.0

package lspcmd

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeModel(t *testing.T, dir, name string, size int) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	text := "package P {}\n" + strings.Repeat(" ", size)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(t *testing.T, d diskFiles, folder string) []string {
	t.Helper()
	var out []string
	for _, f := range d.List(context.Background(), []string{pathToURI(folder)}) {
		rel, err := filepath.Rel(folder, uriToPath(f.URI))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out
}

func TestBuildOutputIsNotLoaded(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "build") // the folder itself may have such a name
	for _, name := range []string{"a.sysml", "src/b.kerml", "target/c.sysml", "x/build/d.sysml", "out/e.sysml", "dist/f.sysml", "node_modules/g.sysml", ".git/h.sysml"} {
		writeModel(t, dir, name, 0)
	}
	got := names(t, diskFiles{maxFiles: 100, maxBytes: 1 << 20}, dir)
	if strings.Join(got, " ") != "a.sysml src/b.kerml" {
		t.Errorf("loaded %v", got)
	}
}

func TestTheCapsLeaveFilesOutAndSayHowMany(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.sysml", "b.sysml", "c.sysml", "d.sysml"} {
		writeModel(t, dir, name, 100)
	}
	for name, c := range map[string]struct {
		files, bytes int
		want         string
	}{
		"by number": {2, 1 << 20, "loaded=2 leftOut=2"},
		"by size":   {100, 250, "loaded=2 leftOut=2"},
	} {
		var log bytes.Buffer
		d := diskFiles{log: slog.New(slog.NewTextHandler(&log, nil)), maxFiles: c.files, maxBytes: c.bytes}
		if got := names(t, d, dir); len(got) != 2 {
			t.Errorf("%s: loaded %v", name, got)
		}
		if !strings.Contains(log.String(), c.want) {
			t.Errorf("%s: log %q, want %s", name, log.String(), c.want)
		}
	}
}

func TestSkipSaysWhatReadingTheFoldersLeavesOut(t *testing.T) {
	root := t.TempDir()
	folders := []string{pathToURI(root)}
	for name, want := range map[string]bool{
		"a.sysml":              false,
		"src/b.sysml":          false,
		"node_modules/c.sysml": true,
		"x/build/d.sysml":      true,
		".git/e.sysml":         true,
		"x/.hidden/f.sysml":    true,
	} {
		if got := (diskFiles{}).Skip(pathToURI(filepath.Join(root, name)), folders); got != want {
			t.Errorf("Skip(%s) = %v, want %v", name, got, want)
		}
	}
}
