// SPDX-License-Identifier: EPL-2.0

package sysml

import (
	"fmt"
	"reflect"
	"testing"
)

const constraintSource = `package P {
    requirement def MassReq {
        attribute massActual : ScalarValues::Integer;
        attribute massLimit : ScalarValues::Integer = 2000;
        assume constraint { massLimit > 0 }
        require constraint { massActual <= massLimit }
    }
    requirement r : MassReq { attribute :>> massActual = 1800; }
    requirement r2 : MassReq { attribute :>> massActual = 2500; }
    requirement r3 : MassReq;
    requirement r4 : MassReq { attribute :>> massActual = 1800; attribute :>> massLimit = 1000; }
    constraint def Ok { in attribute x : ScalarValues::Integer; x > 0 }
    constraint plain : Ok { in attribute :>> x = 5; }
    constraint notBool { 1 + 1 }
    calc def Range {
        in attribute tankSize : ScalarValues::Integer;
        in attribute consumption : ScalarValues::Integer;
        return attribute range : ScalarValues::Integer = tankSize / consumption;
    }
    calc rc : Range { in attribute :>> tankSize = 40; in attribute :>> consumption = 8; }
    calc def Loop { in attribute n : ScalarValues::Integer; return attribute m : ScalarValues::Integer = Loop(n); }
    calc def Doubled { in attribute x : ScalarValues::Integer; x * 2 }
    part def Pt;
    attribute inv = Range(40, 8);
    attribute inv2 = Range(tankSize = 80, consumption = 8);
    attribute inv3 = Range(40);
    attribute inv4 = Range(40, 8, 2);
    attribute looped = Loop(1);
    attribute twice = Doubled(21);
    attribute nested = Range(Doubled(20), 4) + 1;
}`

func TestEvalRequirement(t *testing.T) {
	w, _, diags := checked(t, "c.sysml", []byte(constraintSource))
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	// "kind result" for each constraint, in order
	outcomes := func(name string) []string {
		var out []string
		for _, o := range w.EvalRequirement(w.Lookup(name)) {
			out = append(out, o.Kind+" "+o.Result.String())
		}
		return out
	}
	for name, want := range map[string][]string{
		// the usage gives the definition's attribute a value
		"P::r":  {"assume true", "require true"},
		"P::r2": {"assume true", "require false"},
		// no value for massActual: not determined, and it says which
		"P::r3": {"assume true", "require not determined: P::MassReq::massActual has no value"},
		// the usage overrides the default the definition gives massLimit
		"P::r4": {"assume true", "require false"},
		// the definition alone
		"P::MassReq": {"assume true", "require not determined: P::MassReq::massActual has no value"},
	} {
		if got := outcomes(name); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
	for _, o := range w.EvalRequirement(w.Lookup("P::r3")) {
		if o.Constraint == nil || o.Result.Source == nil || o.Result.Span.Start.Line == 0 {
			t.Errorf("no provenance: %+v", o)
		}
	}
	if w.EvalRequirement(w.Lookup("P::Range")) != nil || w.EvalRequirement(nil) != nil {
		t.Error("only a requirement has outcomes")
	}
}

func TestEvalConstraint(t *testing.T) {
	w, _, _ := checked(t, "c.sysml", []byte(constraintSource))
	for _, c := range []struct {
		what   string
		got    Result
		status Status
		value  any
		reason string
	}{
		{"a usage is its own context", w.EvalConstraint(w.Lookup("P::plain"), nil), Determined, true, ""},
		{"a definition has no values", w.EvalConstraint(w.Lookup("P::Ok"), nil), NotDetermined, nil, "P::Ok::x has no value"},
		{"a constraint is a boolean", w.EvalConstraint(w.Lookup("P::notBool"), nil), NotEvaluable, nil, "a constraint must be a boolean, not integer"},
		{"not a constraint", w.EvalConstraint(w.Lookup("P::Range"), nil), NotEvaluable, nil, "not a constraint"},
		{"nothing", w.EvalConstraint(nil, nil), NotEvaluable, nil, "not a constraint"},
	} {
		if c.got.Status != c.status || c.got.Value != c.value || c.got.Reason != c.reason {
			t.Errorf("%s: %+v", c.what, c.got)
		}
	}
	// the same constraint for two requirements
	c := w.EvalRequirement(w.Lookup("P::r"))[1].Constraint
	if a, b := w.EvalConstraint(c, w.Lookup("P::r")), w.EvalConstraint(c, w.Lookup("P::r2")); a.Value != true || b.Value != false {
		t.Errorf("r: %v, r2: %v", a, b)
	}
}

func TestEvalCalculation(t *testing.T) {
	w, _, _ := checked(t, "c.sysml", []byte(constraintSource))
	type in = map[string]any
	for _, c := range []struct {
		what   string
		calc   string
		inputs in
		want   string
	}{
		{"a usage binds its inputs", "P::rc", nil, "5"},
		{"and the caller can override one", "P::rc", in{"consumption": 4}, "10"},
		{"a definition needs its inputs", "P::Range", nil, "not determined: P::Range::tankSize has no value"},
		{"given", "P::Range", in{"tankSize": 40, "consumption": 10}, "4"},
		{"a real result", "P::Range", in{"tankSize": 7, "consumption": 2}, "3.5"},
		{"a float input", "P::Range", in{"tankSize": 9.0, "consumption": 2}, "4.5"},
		{"one missing", "P::Range", in{"tankSize": 40}, "not determined: P::Range::consumption has no value"},
		{"no such input", "P::Range", in{"nope": 1}, "not evaluable: P::Range has no input nope"},
		{"an input of the wrong kind", "P::Range", in{"tankSize": []int{1}}, "not evaluable: input tankSize is a []int, not a boolean, number or string"},
		{"a result expression", "P::Doubled", in{"x": 4}, "8"},
		{"division by zero is not a value", "P::Range", in{"tankSize": 1, "consumption": 0}, "not evaluable: cannot apply / to 1 and 0"},
		{"not a calculation", "P::Pt", nil, "not evaluable: not a calculation"},
	} {
		if got := w.EvalCalculation(w.Lookup(c.calc), c.inputs).String(); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
}

func TestEvalInvocationOfAModelsOwnCalculation(t *testing.T) {
	w, doc, _ := checked(t, "c.sysml", []byte(constraintSource))
	got := map[string]string{}
	doc.Root.Walk(func(e *Element) {
		if !e.IsA("AttributeUsage") || e.Text("declaredName") == "" {
			return
		}
		for _, r := range e.Children("ownedRelationship") {
			if r.IsA("FeatureValue") {
				for _, x := range r.Children("ownedRelatedElement") {
					got[e.Text("declaredName")] = w.Eval(x).String()
				}
			}
		}
	})
	for name, want := range map[string]string{
		"inv":    "5",                                                  // Range(40, 8)
		"inv2":   "10",                                                 // named arguments
		"inv3":   "not determined: P::Range::consumption has no value", // an argument left out
		"inv4":   "not evaluable: P::Range takes 2 inputs, got more",   // too many
		"looped": "not evaluable: P::Loop calls itself too deeply",     // no value is guessed
		"twice":  "42",                                                 // a result expression
		"nested": "11",                                                 // Range(Doubled(20), 4) + 1
	} {
		if got[name] != want {
			t.Errorf("%s: %q, want %q", name, got[name], want)
		}
	}
}

// A requirement whose attribute is bound to a value held on nested parts
// (ac.navigation.positionErrorM) is evaluated through the chain.
func TestEvalRequirementThroughAFeatureChain(t *testing.T) {
	w, _, diags := checked(t, "chain.sysml", []byte(`package T {
    private import ScalarValues::*;
    part def Nav { attribute positionErrorM : Real = 5.0; }
    part def Eng { attribute thrust : Real = 3.0; }
    part def Ac  { part navigation : Nav; part engines : Eng [2]; part spares : Eng [0..*]; }
    part ac : Ac;
    part ac7 : Ac { part :>> navigation { attribute :>> positionErrorM = 7.0; } }

    requirement def R;
    requirement positionAccuracy : R {
        attribute positionErrorM : Real = ac.navigation.positionErrorM;
        require constraint { positionErrorM <= 10.0 }
    }
    requirement redefined : R {
        attribute e : Real = ac7.navigation.positionErrorM;
        require constraint { e == 7.0 }
    }
    requirement sequence : R {
        attribute t : Real = ac.engines.thrust;
        require constraint { t <= 6.0 }
    }
    requirement unbounded : R {
        attribute t : Real = ac.spares.thrust;
        require constraint { t <= 6.0 }
    }
    satisfy positionAccuracy by ac;
}`))
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	for name, want := range map[string]string{
		"T::positionAccuracy": "require true",
		"T::redefined":        "require true",
		"T::sequence":         "require not evaluable: engines has a multiplicity that allows 2 values, so ac.engines is a sequence of values, not one",
		"T::unbounded":        "require not evaluable: spares has an unbounded multiplicity, so ac.spares is a sequence of values, not one",
	} {
		outs := w.EvalRequirement(w.Lookup(name))
		if len(outs) != 1 {
			t.Fatalf("%s: %d outcomes", name, len(outs))
		}
		if got := outs[0].Kind + " " + outs[0].Result.String(); got != want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
}

// A satisfy gives a requirement its subject, and the attributes it redefines,
// for the constraints of the satisfy itself: s.x is ac.x, and a value redefined
// in the satisfy is seen. The requirement alone has neither.
func TestEvalASatisfyBindsTheSubject(t *testing.T) {
	w, doc, diags := checked(t, "s.sysml", []byte(`package T {
    private import ScalarValues::*;
    part def Ac  { attribute x : Real; }
    part ac : Ac { attribute :>> x = 4.0; }
    requirement def R { attribute x : Real; require constraint { x <= 10.0 } }
    requirement viaSatisfy : R;
    satisfy viaSatisfy by ac { attribute :>> x = ac.x; }
    requirement bySubject : R { subject s : Ac; attribute :>> x = s.x; }
    satisfy bySubject by ac;
}`))
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	var satisfies []*Element
	doc.Root.Walk(func(e *Element) {
		if e.IsA("SatisfyRequirementUsage") {
			satisfies = append(satisfies, e)
		}
	})
	if len(satisfies) != 2 {
		t.Fatalf("%d satisfy usages", len(satisfies))
	}
	for i, s := range satisfies {
		outs := w.EvalRequirement(s)
		if len(outs) != 1 || outs[0].Result.String() != "true" {
			t.Errorf("satisfy %d: %+v", i, outs)
		}
	}
	// the requirement on its own has no subject to take the value from
	if outs := w.EvalRequirement(w.Lookup("T::bySubject")); len(outs) != 1 || outs[0].Result.Status == Determined {
		t.Errorf("the requirement alone: %+v", outs)
	}
}

// size of a feature that has no values is its multiplicity, when that is one
// number: engines : Engine[2] says the aircraft has two. A range has no single
// answer and says so. size of values counts them.
func TestEvalSizeOfAMultiplicity(t *testing.T) {
	w, doc, diags := checked(t, "size.sysml", []byte(`package T {
    private import SequenceFunctions::*;
    part def Eng;
    part def Tank;
    part def Ac { part engines : Eng [2]; part tanks : Tank [1..3]; part many : Tank [*]; }
    part ac : Ac;
    requirement atLeastTwo { require constraint { size(ac.engines) >= 2 } }
    requirement three { require constraint { size(ac.engines) == 3 } }
    requirement range { require constraint { size(ac.tanks) >= 2 } }
    requirement unbounded { require constraint { size(ac.many) >= 2 } }
    attribute vals = (1, 2, 3);
    attribute n = size(vals);
}`))
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	for name, want := range map[string]string{
		"T::atLeastTwo": "require true",
		"T::three":      "require false",
		"T::range":      "require not determined: tanks has the multiplicity 1..3, so its number of values is not one number",
		"T::unbounded":  "require not determined: many has the multiplicity 0..*, so its number of values is not one number",
	} {
		outs := w.EvalRequirement(w.Lookup(name))
		if len(outs) != 1 {
			t.Fatalf("%s: %d outcomes", name, len(outs))
		}
		if got := outs[0].Kind + " " + outs[0].Result.String(); got != want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
	doc.Root.Walk(func(e *Element) {
		if e.Text("declaredName") == "n" && e.IsA("AttributeUsage") {
			for _, r := range e.Children("ownedRelationship") {
				for _, x := range r.Children("ownedRelatedElement") {
					if got := w.Eval(x); got.Status != Determined || got.Value != int64(3) {
						t.Errorf("size of three values: %+v", got)
					}
				}
			}
		}
	})
}

// A subrequirement's constraint reads the subject of the requirement it is nested in, which a satisfy usage of that
// requirement binds: evaluated for the satisfy usage, `sys.retentionYears` is the value the satisfier gives, including a
// subject that takes its value from another (`subject sys : Sys = spec::sys`) and values given on a nested part.
func TestEvalSubrequirementForTheSatisfier(t *testing.T) {
	for _, c := range []struct {
		name, values string
		want         [3]string // mfa, retention, and deep through a bound subject
	}{
		{"holds", "attribute :>> retentionYears = 7; part :>> auth { attribute :>> mfaEnabled = true; }",
			[3]string{"true", "true", "true"}},
		{"fails", "attribute :>> retentionYears = 3; part :>> auth { attribute :>> mfaEnabled = false; }",
			[3]string{"false", "false", "false"}},
		{"no value", "part :>> auth { }", [3]string{"Req::Auth::mfaEnabled has no value", "Req::Sys::retentionYears has no value",
			"Req::Sys::retentionYears has no value"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := NewWorkspace()
			if _, err := w.Add("m.sysml", []byte(`package Req {
    private import ScalarValues::*;
    part def Sys { part auth : Auth; attribute retentionYears : Integer; }
    part def Auth { attribute mfaEnabled : Boolean; }
    requirement spec {
        subject sys : Sys;
        requirement mfa { require constraint { sys.auth.mfaEnabled == true } }
        requirement retention { require constraint { sys.retentionYears >= 7 } }
        requirement group {
            subject sys : Sys = spec::sys;
            requirement deep { require constraint { sys.retentionYears >= 7 } }
        }
    }
    part acme : Sys { `+c.values+` }
    satisfy spec by acme;
}`)); err != nil {
				t.Fatal(err)
			}
			if ds := w.Resolve(); len(ds) > 0 {
				t.Fatal(ds)
			}
			var satisfy *Element
			w.Lookup("Req").Walk(func(e *Element) {
				if e.IsA("SatisfyRequirementUsage") {
					satisfy = e
				}
			})
			for i, name := range []string{"mfa", "retention", "group::deep"} {
				outcomes := w.EvalRequirement(w.Lookup("Req::spec::" + name))
				if len(outcomes) != 1 {
					t.Fatalf("%s: %d outcomes", name, len(outcomes))
				}
				r := w.EvalConstraint(outcomes[0].Constraint, satisfy)
				got := r.Reason
				if r.Status == Determined {
					got = fmt.Sprint(r.Value)
				}
				if got != c.want[i] {
					t.Errorf("%s: got %q, want %q", name, got, c.want[i])
				}
			}
		})
	}
}

// evalNested evaluates each required constraint of the named requirements (nested in spec, in the model's package Req) for the
// satisfy usage, and gives "true", "false" or the reason it has no value.
func evalNested(t *testing.T, src string, names ...string) []string {
	t.Helper()
	w, _ := NewWorkspace()
	if _, err := w.Add("m.sysml", []byte(src)); err != nil {
		t.Fatal(err)
	}
	if ds := w.Resolve(); len(ds) > 0 {
		t.Fatal(ds)
	}
	var satisfy *Element
	w.Lookup("Req").Walk(func(e *Element) {
		if e.IsA("SatisfyRequirementUsage") {
			satisfy = e
		}
	})
	var out []string
	for _, name := range names {
		req := w.Lookup("Req::spec::" + name)
		outcomes := w.EvalRequirement(req)
		if len(outcomes) != 1 {
			t.Fatalf("%s: %d outcomes", name, len(outcomes))
		}
		r := w.EvalConstraintFor(outcomes[0].Constraint, req, satisfy)
		if r.Status == Determined {
			out = append(out, fmt.Sprint(r.Value))
		} else {
			out = append(out, r.Reason)
		}
	}
	return out
}

// The attributes of a requirement usage take their values from expressions that read the subject
// (`:>> measured = sys.availability`), and those are read from what the satisfy usage names; a literal is as it was, and an
// attribute with no value still has none.
func TestEvalAttributeValuesReadTheSatisfier(t *testing.T) {
	const model = `package Req {
    private import ScalarValues::*;
    part def Sys { attribute availability : Real; attribute other : Real; }
    requirement def MinAvail {
        subject target;
        attribute measured : Real;
        attribute required : Real;
        require constraint { measured >= required }
    }
    requirement spec {
        subject sys : Sys;
        requirement avail : MinAvail {
            subject target = sys;
            attribute :>> measured = sys.availability;
            attribute :>> required = 0.999;
        }
        requirement unbound : MinAvail {
            subject target = sys;
            attribute :>> measured = sys.other;
            attribute :>> required = 0.999;
        }
        requirement unset : MinAvail {
            subject target = sys;
            attribute :>> required = 0.999;
        }
    }
    part acme : Sys { attribute :>> availability = %s; }
    satisfy spec by acme;
}`
	for _, c := range []struct {
		value string
		want  []string
	}{
		{"0.9995", []string{"true", "Req::Sys::other has no value", "Req::MinAvail::measured has no value"}},
		{"0.99", []string{"false", "Req::Sys::other has no value", "Req::MinAvail::measured has no value"}},
	} {
		if got := evalNested(t, fmt.Sprintf(model, c.value), "avail", "unbound", "unset"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("availability %s: got %q, want %q", c.value, got, c.want)
		}
	}
}

// forAll and exists over the instances of a part (the specification gives the library's abstract functions no body): a
// feature's instances all have the values the model gives the feature; with no instances forAll is true and exists false.
// Over values they take each in turn, and select, reject and collect give the values they pick or make.
func TestEvalCollectionFunctions(t *testing.T) {
	const model = `package Req {
    private import ControlFunctions::*;
    private import SequenceFunctions::*;
    private import ScalarValues::*;
    part def Sys { part items : Item[0..*]; attribute scores : Integer[0..*]; }
    part def Item { attribute ok : Boolean; }
    requirement spec {
        subject sys : Sys;
        requirement allOk {
            subject items : Item[0..*] = sys.items;
            require constraint { items->forAll { in i : Item; i.ok } }
        }
        requirement someOk {
            subject items : Item[0..*] = sys.items;
            require constraint { items->exists { in i : Item; i.ok } }
        }
        requirement scoresPositive { require constraint { sys.scores->forAll { in s; s > 0 } } }
        requirement someBig { require constraint { sys.scores->exists { in s; s > 5 } } }
        requirement bigOnes { require constraint { sys.scores->select { in s; s > 1 }->size() == 2 } }
        requirement smallOnes { require constraint { sys.scores->reject { in s; s > 1 }->size() == 1 } }
        requirement doubled { require constraint { sys.scores->collect { in s; s * 2 }#(3) == 6 } }
        requirement hasItems { require constraint { notEmpty(sys.items) } }
        requirement noItems { require constraint { isEmpty(sys.items) } }
    }
    part acme : Sys {
        part :>> items%s { attribute :>> ok = %s; }
        attribute :>> scores = (1, 2, 3);
    }
    satisfy spec by acme;
}`
	names := []string{"allOk", "someOk", "scoresPositive", "someBig", "bigOnes", "smallOnes", "doubled", "hasItems", "noItems"}
	for _, c := range []struct {
		name, mult, ok string
		want           []string
	}{
		{"holds", "[2]", "true", []string{"true", "true", "true", "false", "true", "true", "true", "true", "false"}},
		{"fails", "[2]", "false", []string{"false", "false", "true", "false", "true", "true", "true", "true", "false"}},
		{"no instances", "[0]", "false", []string{"true", "false", "true", "false", "true", "true", "true", "false", "true"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := evalNested(t, fmt.Sprintf(model, c.mult, c.ok), names...); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// A collection of structures that the satisfier never mentions has no declared instances, which is what the reason says: not a
// missing value of the element type, which the expression would read if it were taken to have some. The same for exists, and for
// the functions that are not evaluated over structures. A redefinition gives instances ([2] with values, an open multiplicity), or
// none ([0]: forAll is vacuously true).
func TestEvalCollectionOfStructuresThatIsNeverMentioned(t *testing.T) {
	const model = `package Req {
    private import ControlFunctions::*;
    private import SequenceFunctions::*;
    private import ScalarValues::*;
    part def Sys { part items : Item[0..*]; part pair : Item[2]; }
    part def Item { attribute n : Integer; }
    requirement spec {
        subject sys : Sys;
        requirement allPositive {
            subject items : Item[0..*] = sys.items;
            require constraint { items->forAll { in i : Item; i.n > 0 } }
        }
        requirement somePositive {
            subject items : Item[0..*] = sys.items;
            require constraint { items->exists { in i : Item; i.n > 0 } }
        }
        requirement picked {
            subject items : Item[0..*] = sys.items;
            require constraint { items->select { in i : Item; i.n > 0 }->size() == 1 }
        }
        requirement notNone { require constraint { notEmpty(sys.items) } }
        requirement pairPositive {
            subject pair : Item[2] = sys.pair;
            require constraint { pair->forAll { in i : Item; i.n > 0 } }
        }
    }
    part acme : Sys { %s }
    satisfy spec by acme;
}`
	const notEvaluated = "select of a collection of structures (Req::acme::items) has no value to evaluate: only forAll and exists are"
	names := []string{"allPositive", "somePositive", "picked", "notNone", "pairPositive"}
	const unmentioned = "items (Req::Sys::items) has the multiplicity 0..* and no instances of it are declared"
	const pairNoValue = "Req::Item::n has no value"
	for _, c := range []struct {
		name, body string
		want       []string
	}{
		// the reduced repro: nothing about items, so no instances are declared; pair is [2] so it has instances, with no values
		{"never mentioned", "", []string{unmentioned, unmentioned, unmentioned,
			"items has the multiplicity 0..*, so its number of values is not one number", pairNoValue}},
		{"redefined [0]", "part :>> items[0];", []string{"true", "false", "false", "false", pairNoValue}},
		{"redefined [2] with values", "part :>> items[2] { attribute :>> n = 1; }", []string{"true", "true", notEvaluated, "true", pairNoValue}},
		{"redefined, multiplicity open", "part :>> items { attribute :>> n = 1; }", []string{"true", "true", notEvaluated,
			"items has the multiplicity 0..*, so its number of values is not one number", pairNoValue}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := evalNested(t, fmt.Sprintf(model, c.body), names...); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
