// SPDX-License-Identifier: EPL-2.0

package sysml

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// unnamedAtTop is n files, each with a package and an unnamed usage at the top
// level, typed by a definition of the file before: what test models often look
// like.
func unnamedAtTop(t *testing.T, n int) *Workspace {
	t.Helper()
	w, err := NewWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		j := (i + n - 1) % n
		src := fmt.Sprintf("package P%d { part def D%d; }\nprivate import P%d::*;\npart : D%d;\naction { }\n", i, i, j, j)
		if _, err := w.Add(fmt.Sprintf("f%d.sysml", i), []byte(src)); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// Finding a name in the global scope must not look at what each unnamed
// top-level feature would be called by resolving its types or what it
// redefines: that recursed through all of them, and 25 files of any of these did
// not finish.
func TestUnnamedTopLevelFeaturesThatDoNotResolve(t *testing.T) {
	for name, src := range map[string]string{
		"a type that is not there":         "package P%d { part def D; }\npart : Missing;\n",
		"a redefinition of nothing":        "package P%d { part p; }\npart :>> missing;\n",
		"redefinitions of the same name":   "part :>> x%d;\n",
		"occurrences, performs and a flow": "package P%d { part def D; }\noccurrence : Nowhere;\nperform action : A;\nflow of Missing from a to b;\n",
	} {
		t.Run(name, func(t *testing.T) {
			w, err := NewWorkspace()
			if err != nil {
				t.Fatal(err)
			}
			for i := range 200 {
				text := src
				if strings.Contains(text, "%d") {
					text = fmt.Sprintf(src, i)
				}
				if _, err := w.Add(fmt.Sprintf("f%d.sysml", i), []byte(text)); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			diags, err := w.ResolveContext(ctx)
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			if len(diags) < 200 {
				t.Errorf("%d diagnostics, want at least one for each of the 200 files", len(diags))
			}
		})
	}
}

// A top-level feature with no name of its own is still found by the name of
// what it redefines, from another file.
func TestATopLevelRedefinitionIsFoundByTheNameItTakes(t *testing.T) {
	w, err := NewWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	add := func(name, src string) *Document {
		d, err := w.Add(name, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	add("a.sysml", "package A { attribute mass : ScalarValues::Real; }")
	add("b.sysml", "attribute :>> A::mass;")
	use := add("c.sysml", "attribute copy :> mass;")
	if diags := w.Resolve(); len(diags) != 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	var target *Element
	use.Root.Walk(func(e *Element) {
		for _, p := range e.Props {
			if r, ok := p.Value.(*Ref); ok && r.Name == "mass" {
				target = r.Target
			}
		}
	})
	if target == nil || w.FileOf(target) != "b.sysml" {
		t.Errorf("mass resolved to %v in %q, want the redefinition in b.sysml", target, w.FileOf(target))
	}
}

// A context that ends stops a resolution, even one deep in a lookup, and the
// workspace can be resolved afterwards.
func TestResolveStopsPromptlyAndCanBeRunAgain(t *testing.T) {
	w := unnamedAtTop(t, 600)
	w.Add("broken.sysml", []byte("part x : Missing;"))
	for _, after := range []time.Duration{time.Millisecond, 5 * time.Millisecond, 20 * time.Millisecond} {
		ctx, cancel := context.WithTimeout(context.Background(), after)
		start := time.Now()
		_, err := w.ResolveContext(ctx)
		if err == nil {
			_, err = w.ValidateContext(ctx)
		}
		cancel()
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("after %v: %v", after, err)
		}
		if err != nil && time.Since(start) > after+2*time.Second {
			t.Errorf("stopping after %v took %v", after, time.Since(start))
		}
	}
	diags := w.Resolve()
	if len(diags) != 1 || !strings.Contains(diags[0].Message, "Missing") {
		t.Errorf("after interruptions: %v", diags)
	}
}
