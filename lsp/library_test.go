// SPDX-License-Identifier: EPL-2.0

package lsp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// lineOf is the line and column of the first occurrence of what in text.
func lineOf(t *testing.T, text, what string) (int, int) {
	t.Helper()
	i := strings.Index(text, what)
	if i < 0 {
		t.Fatalf("%q not found", what)
	}
	line := strings.Count(text[:i], "\n")
	return line, i - (strings.LastIndex(text[:i], "\n") + 1)
}

// The client opens the library files go to definition sends it to. They stay
// the library: they are not added again as documents of the user's (which
// would declare every library package twice), and the server answers inside
// them.
func TestALibraryFileTheClientOpensStaysTheLibrary(t *testing.T) {
	for name, libraryURI := range map[string]func(string) string{
		"sysml-library URIs": nil, // the default
		"file URIs":          func(p string) string { return "file:///cache/" + p },
	} {
		t.Run(name, func(t *testing.T) {
			c := startWith(t, Options{Debounce: 10 * time.Millisecond, LibraryURI: libraryURI}, nil)
			c.initialize()
			const user = "file:///work/garage.sysml"
			c.open(user, "package Garage {\n    part car : Parts::Part;\n}\n")
			c.diagnostics(user, none)

			var def Location
			json.Unmarshal(c.call("textDocument/definition", at(user, 1, 23)), &def)
			if !strings.Contains(def.URI, "Parts.sysml") {
				t.Fatalf("definition of Parts::Part: %+v", def)
			}
			text, ok := LibraryText("Systems Library/Parts.sysml")
			if !ok {
				t.Fatal("no library text")
			}
			c.open(def.URI, text)

			// the user's document still resolves to the one Parts::Part
			c.change(user, 2, "package Garage {\n    part car : Parts::Part;\n    part van : Parts::Part;\n}\n")
			c.diagnostics(user, none)
			var again Location
			json.Unmarshal(c.call("textDocument/definition", at(user, 2, 23)), &again)
			if again != def {
				t.Errorf("definition after opening the library file: %+v, want %+v", again, def)
			}
			// the definition request was answered after the open was handled
			if n := c.srv.Stats().Documents; n != 1 {
				t.Errorf("the session holds %d documents after the library file was opened, want 1 (the user's)", n)
			}

			// inside the library file: hover, and go to definition of a
			// reference that Resolve left unresolved
			line, col := lineOf(t, text, "part def Part")
			var h Hover
			json.Unmarshal(c.call("textDocument/hover", at(def.URI, line, col+10)), &h)
			if !strings.Contains(h.Contents.Value, "Parts::Part") {
				t.Errorf("hover in the library file: %q", h.Contents.Value)
			}
			itemLine, itemCol := lineOf(t, text[strings.Index(text, "part def Part"):], ":> Item")
			itemLine += line
			if itemLine == line {
				itemCol += col
			}
			var toItem Location
			json.Unmarshal(c.call("textDocument/definition", at(def.URI, itemLine, itemCol+4)), &toItem)
			if !strings.Contains(toItem.URI, "Items.sysml") {
				t.Errorf("definition of Item from inside Parts.sysml: %+v", toItem)
			}
		})
	}
}

func TestTheOutlineOfALibraryFile(t *testing.T) {
	c := start(t)
	c.initialize()
	var syms []DocumentSymbol
	uri := LibraryURI("Systems Library/Parts.sysml")
	json.Unmarshal(c.call("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": uri}}), &syms)
	if len(syms) != 1 || syms[0].Name != "Parts" || len(syms[0].Children) == 0 {
		t.Fatalf("outline of Parts.sysml: %+v", syms)
	}
}

func TestTheLibraryFilesAndTheirText(t *testing.T) {
	c := start(t)
	c.initialize()
	var files []LibraryEntry
	json.Unmarshal(c.call("sysml/libraryFiles", map[string]any{}), &files)
	found := false
	for i, f := range files {
		if !strings.HasSuffix(f.Path, ".sysml") && !strings.HasSuffix(f.Path, ".kerml") {
			t.Errorf("not a model file: %s", f.Path)
		}
		if i > 0 && files[i-1].Path >= f.Path {
			t.Errorf("not in path order: %s before %s", files[i-1].Path, f.Path)
		}
		if f.Path == "Systems Library/Parts.sysml" {
			found = true
			if f.URI != LibraryURI(f.Path) {
				t.Errorf("uri of %s: %s", f.Path, f.URI)
			}
		}
	}
	if !found {
		t.Fatalf("Parts.sysml is not listed among %d files", len(files))
	}
	var got struct{ Text string }
	json.Unmarshal(c.call("sysml/libraryFile", map[string]any{"uri": LibraryURI("Systems Library/Parts.sysml")}), &got)
	if want, _ := LibraryText("Systems Library/Parts.sysml"); got.Text != want {
		t.Errorf("libraryFile text: %d bytes, want %d", len(got.Text), len(want))
	}
}
