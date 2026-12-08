// SPDX-License-Identifier: EPL-2.0

package sysml

import (
	"fmt"
	"strings"
	"testing"
)

// valueDiagnostics validates one file and lists its diagnostics as
// "line:column: message".
func valueDiagnostics(t *testing.T, src string) []string {
	t.Helper()
	w, err := NewWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Add("probe.sysml", []byte(src)); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range append(w.Resolve(), w.Validate()...) {
		out = append(out, fmt.Sprintf("%d:%d: %s", d.Span.Start.Line, d.Span.Start.Column, d.Message))
	}
	return out
}

// The values bound to features are checked against the features' types: a
// literal, a number in a unit, or a reference whose type does not conform is
// reported, and a value whose type cannot be told is not.
func TestValuesMustConformToTheFeaturesTypes(t *testing.T) {
	const typeProbe = `package TypeProbe {
    private import ScalarValues::*;
    private import Time::*;
    attribute a : DurationValue = 2.0;          // expected error: Real is not a DurationValue (missing unit)
    attribute b : DurationValue = "hello";      // expected error: String → DurationValue
    attribute c : Boolean = 2.0;                // expected error: Real → Boolean
    attribute d : Integer = "text";             // expected error: String → Integer
    attribute e : DurationValue = 2.0 [SI::s];  // OK
    attribute f : Real = 7;                     // OK: Integer specializes Real
}
`
	want := []string{
		"4:35: Bound features should have conforming types: the value is a ScalarValues::Real, and a is a ISQBase::DurationValue",
		"5:35: Bound features should have conforming types: the value is a ScalarValues::String, and b is a ISQBase::DurationValue",
		"6:29: Bound features should have conforming types: the value is a ScalarValues::Real, and c is a ScalarValues::Boolean",
		"7:29: Bound features should have conforming types: the value is a ScalarValues::String, and d is a ScalarValues::Integer",
	}
	if got := valueDiagnostics(t, typeProbe); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Redefinitions with values, units, chains, enumerations and the user's own
// quantity types.
func TestValueConformanceCases(t *testing.T) {
	const more = `package More {
    private import ScalarValues::*;
    private import ISQ::*;
    private import SI::*;
    private import Quantities::*;
    attribute def Timer { attribute maxSeconds : DurationValue; attribute count : Integer; }
    attribute t1 : Timer { attribute :>> maxSeconds = 2.0; }          // error
    attribute t2 : Timer { attribute :>> maxSeconds = 2.0 [s]; }      // ok
    attribute t3 : Timer { attribute :>> count = -3; }                // ok
    attribute t4 : Timer { attribute :>> count = -3.5; }              // ok: Real and Integer conform one way
    attribute speed : SpeedValue = 10 [m/s];                          // ok: derived unit, not checked beyond quantity
    attribute width : LengthValue = 3 [kg];                           // error: mass for a length
    attribute length : LengthValue = width;                           // ok
    attribute flag : Boolean = t1.maxSeconds;                         // error: a chain to a DurationValue
    attribute ok2 : DurationValue = t2.maxSeconds;                    // ok
    enum def Colour { red; green; }
    attribute c1 : Colour = Colour::red;                              // ok
    attribute c2 : Colour = 3;                                        // error
    attribute def MyLength :> ScalarQuantityValue { attribute :>> num : Real; attribute :>> mRef : LengthUnit; }
    attribute mine : MyLength = 4 [m];                                // ok: a user quantity measured in a LengthUnit
    attribute furlong : LengthUnit = 201.168 [m];                     // ok: a unit given as a number of another
    attribute untyped = 5;                                            // ok: nothing declared
    attribute big : Real = 1 + 2;                                     // ok: not determined, not checked
}
`
	want := []string{
		"7:55: Bound features should have conforming types: the value is a ScalarValues::Real, and maxSeconds is a ISQBase::DurationValue",
		"12:37: Bound features should have conforming types: the value is a quantity in kilogram, and width is a ISQBase::LengthValue",
		"14:32: Bound features should have conforming types: the value is maxSeconds, a ISQBase::DurationValue, and flag is a ScalarValues::Boolean",
		"18:29: Bound features should have conforming types: the value is a ScalarValues::Integer, and c2 is a More::Colour",
	}
	if got := valueDiagnostics(t, more); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A satisfy usage with no `by`, in a definition or usage, is satisfied by what contains it, which must conform to the
// subject of the requirement as a written `by` must. A satisfy in a package, one in an untyped container and one of a
// requirement with no subject are not checked.
func TestImplicitSatisfierMustConformToTheSubject(t *testing.T) {
	const src = `package Impl {
    part def Sub;
    part def Wrong;
    part def Sys { part sub : Sub; part many : Sub[3]; }
    requirement def R { subject s : Sub; }
    requirement r : R;
    requirement free;
    part ok : Sub { satisfy r; }
    part bad : Wrong { satisfy r; }
    part untyped { satisfy r; }
    part def DefOk :> Sub { satisfy r; }
    part def DefBad { satisfy r; }
    part explicit : Wrong { satisfy r by ok; }
    part nosubject : Wrong { satisfy free; }
    part sys : Sys {
        part :>> sub { satisfy r; }
        part :>> many[3] { satisfy r; }
    }
    satisfy r;
}
`
	want := []string{
		"9:24: Bound features should have conforming types: the value is bad, a Impl::Wrong, and s is a Impl::Sub",
		"12:23: Bound features should have conforming types: the value is DefBad, a Impl::DefBad, and s is a Impl::Sub",
	}
	if got := valueDiagnostics(t, src); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
