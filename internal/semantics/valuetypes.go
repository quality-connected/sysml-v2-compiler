// SPDX-License-Identifier: EPL-2.0
//
// The conformance rule follows the pilot implementation's KerMLValidator
// (doCheckBindingConnector and typesConform, Copyright (c) 2018-2026 Model
// Driven Solutions, Inc. and others, EPL-2.0), which checks the binding
// connector a feature value implies. The types of a value's expression are
// worked out here for the expressions whose type is certain from the source.

package semantics

import (
	"fmt"
	"sort"
	"strings"
)

// The constraint and message the pilot reports for bound features whose types
// do not conform.
const (
	bindingConformance        = "validateBindingConnectorTypeConformance"
	bindingConformanceMessage = "Bound features should have conforming types"
)

// valueTypeIssue checks a feature value written in the source: the value's
// types must conform to the feature's, one way or the other (as the pilot's
// typesConform has it, since a feature's declared type can be more general than
// its value's, and the value's narrower than the type the source gives it). It
// reports nothing when the value's type cannot be told from the source, so that
// a mismatch is only ever reported for certain.
func (w *Workspace) valueTypeIssue(fv *el) *Issue {
	f := fv.Owner
	x := first(w.ownedRelated(fv))
	if f == nil || x == nil || !f.IsA("Feature") {
		return nil
	}
	declared := w.typesOf(f)
	if len(declared) == 0 {
		return nil
	}
	value, what := w.valueTypes(x)
	if len(value) == 0 {
		return nil
	}
	if w.isQuantityExpression(x) && w.anyUnit(declared) {
		// a unit defined as a number of another unit, as the library does
		// (hp : PowerUnit = 745.7 [W])
		return nil
	}
	for _, t := range declared {
		for _, v := range value {
			if w.specializes(v, t) || w.specializes(t, v) {
				return nil
			}
		}
	}
	return &Issue{
		Element:    x,
		Constraint: bindingConformance,
		Message: fmt.Sprintf("%s: the value is %s, and %s is %s", bindingConformanceMessage, what,
			nameOr(w, f, "the feature"), aOneOf(w, declared)),
		Severity: "error",
	}
}

// valueTypes are the types an expression's value certainly has, with words
// for it, or none when that cannot be told from the source: literals, a
// number with a unit, and references to features and feature chains (by the
// types the features are declared with).
func (w *Workspace) valueTypes(x *el) ([]*el, string) {
	literal := func(qn string) ([]*el, string) {
		t := w.libraryElement(qn)
		if t == nil {
			return nil, ""
		}
		return []*el{t}, "a " + QualifiedName(t)
	}
	switch {
	case x.IsA("LiteralInteger"):
		return literal("ScalarValues::Integer")
	case x.IsA("LiteralRational"):
		return literal("ScalarValues::Real")
	case x.IsA("LiteralString"):
		return literal("ScalarValues::String")
	case x.IsA("LiteralBoolean"):
		return literal("ScalarValues::Boolean")
	case x.IsA("FeatureReferenceExpression"), x.IsA("FeatureChainExpression"):
		target := w.namedFeature(x)
		if target == nil {
			return nil, ""
		}
		types := w.typesOf(target)
		if len(types) == 0 {
			return nil, ""
		}
		return types, fmt.Sprintf("%s, %s", nameOr(w, target, "a feature"), aOneOf(w, types))
	case x.IsA("OperatorExpression"):
		args := w.operandsOf(x)
		switch op := x.Text("operator"); {
		case (op == "-" || op == "+") && len(args) == 1 && (args[0].IsA("LiteralInteger") || args[0].IsA("LiteralRational")):
			return w.valueTypes(args[0])
		case op == "[" && len(args) == 2:
			return w.quantityTypes(args[1])
		}
	}
	return nil, ""
}

// isQuantityExpression reports whether an expression is a number given in a
// unit, possibly negated.
func (w *Workspace) isQuantityExpression(x *el) bool {
	return x.IsA("OperatorExpression") && x.Text("operator") == "["
}

// anyUnit reports whether one of the types is a unit (a measurement reference).
func (w *Workspace) anyUnit(types []*el) bool {
	ref := w.libraryElement("MeasurementReferences::TensorMeasurementReference")
	if ref == nil {
		return false
	}
	for _, t := range types {
		if w.specializes(t, ref) {
			return true
		}
	}
	return false
}

// quantityTypes are the types of a number given in a unit (2.0 [SI::s]): the
// quantity value definitions whose measurement reference is of the unit's type
// (ISQ::DurationValue for SI::s), or ScalarQuantityValue when the unit is not a
// library unit of one quantity's type, such as a derived unit (km/h).
func (w *Workspace) quantityTypes(unitArg *el) ([]*el, string) {
	var unit *el
	if unitArg.IsA("FeatureReferenceExpression") {
		unit = w.namedFeature(unitArg)
	}
	what := "a quantity"
	if unit != nil {
		what = "a quantity in " + nameOr(w, unit, "a unit")
		var found []*el
		for _, ut := range w.typesOf(unit) {
			found = append(found, w.quantitiesMeasuredIn(ut)...)
		}
		if len(found) > 0 {
			return found, what
		}
	}
	if t := w.libraryElement("Quantities::ScalarQuantityValue"); t != nil {
		return []*el{t}, what
	}
	return nil, ""
}

// quantitiesMeasuredIn are the quantity value definitions that redefine mRef
// with a unit type (ISQ::DurationValue, whose mRef is a DurationUnit): the
// library's, indexed once for the workspace, and the user's, indexed again when
// the files change. (A workspace is validated one document at a time, so
// indexing for each call was quadratic in the number of files.)
func (w *Workspace) quantitiesMeasuredIn(unitType *el) []*el {
	if w.quantityIndex == nil {
		w.quantityIndex = w.indexQuantities(true)
	}
	if w.userQuantityIndex == nil {
		w.userQuantityIndex = w.indexQuantities(false)
	}
	return append(append([]*el(nil), w.quantityIndex[unitType]...), w.userQuantityIndex[unitType]...)
}

func (w *Workspace) indexQuantities(library bool) map[*el][]*el {
	idx := map[*el][]*el{}
	for _, root := range w.roots {
		if w.isLibrary(root) != library {
			continue
		}
		root.Walk(func(e *el) {
			if !e.IsA("AttributeDefinition") {
				return
			}
			for _, m := range w.rels(e, "FeatureMembership") {
				feat := first(w.ownedRelated(m))
				if feat == nil || w.EffectiveName(feat) != "mRef" || len(w.rels(feat, "Redefinition")) == 0 {
					continue
				}
				for _, r := range w.rels(feat, "FeatureTyping") {
					if u := w.typingTarget(r); u != nil {
						idx[u] = append(idx[u], e)
					}
				}
			}
		})
	}
	return idx
}

// namedFeature is the feature a feature reference or the last link of a
// feature chain names.
func (w *Workspace) namedFeature(x *el) *el {
	for _, m := range w.rels(x, "Membership") {
		if !m.IsA("ParameterMembership") {
			if f := w.memberElement(m); f != nil && f.IsA("Feature") {
				return f
			}
			return nil
		}
	}
	return nil
}

// operandsOf are the argument expressions of an operator expression.
func (w *Workspace) operandsOf(e *el) []*el {
	var args []*el
	for _, m := range w.rels(e, "ParameterMembership") {
		if m.IsA("ReturnParameterMembership") {
			continue
		}
		p := first(w.ownedRelated(m))
		if p == nil {
			return nil
		}
		var arg *el
		for _, fv := range w.rels(p, "FeatureValue") {
			arg = first(w.ownedRelated(fv))
		}
		if arg == nil {
			return nil
		}
		args = append(args, arg)
	}
	return args
}

func nameOr(w *Workspace, e *el, otherwise string) string {
	if n := w.EffectiveName(e); n != "" {
		return n
	}
	return otherwise
}

// aOneOf writes a list of types: "a ISQBase::DurationValue", or "one of ...".
func aOneOf(w *Workspace, types []*el) string {
	var names []string
	seen := map[string]bool{}
	for _, t := range types {
		if n := QualifiedName(t); n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if len(names) == 1 {
		return "a " + names[0]
	}
	return "one of " + strings.Join(names, ", ")
}

// implicitSatisfierIssue checks the binding a satisfy usage with no `by` implies. Written in a definition or usage, it is
// satisfied by what contains it (the specification's 8.4.17.3: `bind subj = Base::things::that`), so that must conform to
// the subject of the requirement it satisfies, as the `by` of one written out has to. It reports nothing when the
// container has no declared type, or the requirement no subject, to compare, so that a mismatch is only ever reported for
// certain.
func (w *Workspace) implicitSatisfierIssue(s *el) *Issue {
	if !s.IsA("SatisfyRequirementUsage") || w.hasSubjectMembership(s) {
		return nil
	}
	owner := w.satisfyOwner(s)
	if owner == nil {
		return nil
	}
	rs := first(w.rels(s, "ReferenceSubsetting"))
	if rs == nil {
		return nil
	}
	req := w.refTarget(rs, "referencedFeature")
	if req == nil {
		return nil
	}
	subject := w.subjectOf(req, map[*el]bool{})
	if subject == nil {
		return nil
	}
	declared := w.typesOf(subject)
	given := []*el{owner}
	if owner.IsA("Feature") {
		given = w.typesOf(owner)
	}
	if len(declared) == 0 || len(given) == 0 {
		return nil
	}
	for _, t := range declared {
		for _, v := range given {
			if w.specializes(v, t) || w.specializes(t, v) {
				return nil
			}
		}
	}
	return &Issue{
		Element:    s,
		Constraint: bindingConformance,
		Message: fmt.Sprintf("%s: the value is %s, and %s is %s", bindingConformanceMessage,
			nameOr(w, owner, "the container")+", "+aOneOf(w, given), nameOr(w, subject, "the subject"), aOneOf(w, declared)),
		Severity: "error",
	}
}

func (w *Workspace) hasSubjectMembership(e *el) bool {
	for _, m := range w.rels(e, "FeatureMembership") {
		if m.IsA("SubjectMembership") {
			return true
		}
	}
	return false
}

// satisfyOwner is the definition or usage that owns a satisfy usage, or nil if a package or nothing does.
func (w *Workspace) satisfyOwner(s *el) *el {
	if o := w.featureOwningType(s); o != nil && (o.IsA("Definition") || o.IsA("Usage")) {
		return o
	}
	return nil
}

// subjectOf is the subject parameter of a requirement: its own, or the first one of what it is typed by or specialises.
func (w *Workspace) subjectOf(req *el, seen map[*el]bool) *el {
	if req == nil || seen[req] {
		return nil
	}
	seen[req] = true
	for _, m := range w.rels(req, "FeatureMembership") {
		if m.IsA("SubjectMembership") {
			return first(w.ownedRelated(m))
		}
	}
	for _, t := range w.typesOf(req) {
		if sub := w.subjectOf(t, seen); sub != nil {
			return sub
		}
	}
	return nil
}
