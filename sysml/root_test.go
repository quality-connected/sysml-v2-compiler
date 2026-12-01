// SPDX-License-Identifier: EPL-2.0

package sysml

import "testing"

func TestRootFindsADocumentAndALibraryFile(t *testing.T) {
	w, err := NewWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := w.Add("fleet.sysml", []byte("package Fleet { part def Truck :> Parts::Part; }"))
	if err != nil {
		t.Fatal(err)
	}
	w.Resolve()
	if got := w.Root("fleet.sysml"); got != doc.Root {
		t.Errorf("Root(fleet.sysml) = %v, want the document's root", got)
	}
	parts := w.Lookup("Parts::Part")
	file := w.FileOf(parts)
	root := w.Root(file)
	if root == nil {
		t.Fatalf("Root(%q) = nil", file)
	}
	if w.FileOf(root) != file {
		t.Errorf("FileOf(Root(%q)) = %q", file, w.FileOf(root))
	}
	if w.Root("nothing.sysml") != nil {
		t.Error("Root of a file that is not there is not nil")
	}
}

func TestReferenceTargetResolvesAReferenceInTheLibrary(t *testing.T) {
	w, err := NewWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	w.Resolve()
	part := w.Lookup("Parts::Part")
	if part == nil {
		t.Fatal("no Parts::Part")
	}
	// Part specializes Item (part def Part :> Item): the Subclassification's
	// superclassifier is a reference that Resolve does not touch.
	var owner *Element
	part.Walk(func(e *Element) {
		if owner == nil && e.IsA("Subclassification") && e.Owner == part {
			owner = e
		}
	})
	if owner == nil {
		t.Fatal("Parts::Part has no Subclassification")
	}
	got := w.ReferenceTarget(owner, "superclassifier")
	if got == nil || QualifiedName(got) != "Items::Item" {
		t.Errorf("ReferenceTarget = %v, want Items::Item", got)
	}
}
