// SPDX-License-Identifier: EPL-2.0

package semantics

import (
	"fmt"
	"strconv"
)

// The control functions that take a collection and an expression to apply to each of its members (the library's
// ControlFunctions::forAll, exists, select, reject and collect) are abstract in the library: the specification gives their
// meaning in words, not a body. They are evaluated here as the specification says.
//
//	items->forAll { in i : Item; i.ok }   every member satisfies the expression; true of no members
//	items->exists { in i : Item; i.ok }   some member does; false of no members
//	values->select { in x; x > 1 }        the members that do, in order (reject: those that do not)
//	values->collect { in x; x * 2 }       the values of the expression for each member, in order
//
// A collection of values (a sequence of numbers, booleans or strings) is taken member by member. A collection of structures
// (a part with a multiplicity, `part :>> items[2] { attribute :>> ok = true; }`) is a feature whose instances all have the
// values the model gives the feature, so the expression is evaluated once, for the feature, with the parameter standing for
// it: that is the answer for every instance. It has no instances if its multiplicity is exactly zero. A feature that a usage
// redefines is taken to have some, since the model has written values for it; one that no usage mentions has some only if its
// multiplicity says so (see overInstances), and is otherwise not worked out. Only forAll and exists are evaluated over structures: what select
// and collect would give is a collection of structures, which an evaluation has no value for.

var collectionFunctions = map[string]bool{
	"ControlFunctions::forAll":  true,
	"ControlFunctions::exists":  true,
	"ControlFunctions::select":  true,
	"ControlFunctions::reject":  true,
	"ControlFunctions::collect": true,
}

// controlFunction evaluates a call of one of the functions above. ok is false when the call is of another function, which the
// caller reports as having no body.
func (ev *evaluator) controlFunction(call, fn *el) (vs []Value, ok bool, err error) {
	name := QualifiedName(fn)
	if !collectionFunctions[name] {
		return nil, false, nil
	}
	short := name[len("ControlFunctions::"):]
	w := ev.w
	args, err := ev.operands(call, 2)
	if err != nil {
		return nil, true, err
	}
	lambda := ev.deferred(args[1])
	if lambda == args[1] || !lambda.IsA("Expression") {
		return nil, true, ev.fail(call, "the second argument of %s is not an expression", short)
	}
	var param *el
	for _, m := range w.rels(lambda, "FeatureMembership") {
		if f := first(w.ownedRelated(m)); f != nil && f.IsA("Feature") && f.Text("direction") == "in" {
			param = f
			break
		}
	}
	body := w.ResultExpression(lambda)
	if param == nil || body == nil {
		return nil, true, ev.fail(call, "the expression of %s has no parameter or no result", short)
	}

	// a collection of structures: the feature that is the collection
	if c := args[0]; c.IsA("FeatureReferenceExpression") || c.IsA("FeatureChainExpression") {
		if f, cerr := ev.chainFeature(c); cerr == nil && f.IsA("OccurrenceUsage") {
			vs, err := ev.overInstances(call, short, f, param, body)
			return vs, true, err
		}
	}

	members, err := ev.eval(args[0])
	if err != nil {
		return nil, true, err
	}
	defer func(old []Value, had bool) {
		if had {
			ev.bound[param] = old
		} else {
			delete(ev.bound, param)
		}
	}(ev.bound[param], ev.bound[param] != nil)
	var out []Value
	var failure error
	for _, m := range members {
		ev.bound[param] = []Value{m}
		rs, rerr := ev.eval(body)
		if short == "collect" {
			if rerr != nil {
				return nil, true, rerr
			}
			out = append(out, rs...)
			continue
		}
		var b bool
		if rerr == nil {
			var isBool bool
			if len(rs) == 1 {
				b, isBool = rs[0].(bool)
			}
			if !isBool {
				rerr = ev.fail(body, "the expression of %s must be a boolean for each member", short)
			}
		}
		if rerr != nil {
			if failure == nil {
				failure = rerr
			}
			continue
		}
		switch short {
		case "forAll":
			if !b {
				return []Value{false}, true, nil
			}
		case "exists":
			if b {
				return []Value{true}, true, nil
			}
		case "select":
			if b {
				out = append(out, m)
			}
		case "reject":
			if !b {
				out = append(out, m)
			}
		}
	}
	if failure != nil {
		return nil, true, failure
	}
	switch short {
	case "forAll":
		return []Value{true}, true, nil
	case "exists":
		return []Value{false}, true, nil
	}
	return out, true, nil
}

// overInstances evaluates forAll or exists over the instances of a feature that is a structure. A feature the model never
// mentions in what is being evaluated (it is the declaration in a definition, such as `part accounts : Account[0..*]`, and no
// usage redefines it) has instances only if its multiplicity says there are some: otherwise the model does not say how many
// there are, which is why the expression cannot be worked out, and the answer must not come from the values of the element type,
// which has none. A usage that redefines the feature (`part :>> items { ... }`) is taken to have instances, since it gives them
// values. A multiplicity of exactly zero has none, so forAll is true of it and exists is false.
func (ev *evaluator) overInstances(call *el, short string, f, param, body *el) ([]Value, error) {
	lo, hi, written := ev.bounds(f)
	if written && hi == 0 {
		switch short {
		case "forAll", "exists":
			return []Value{short == "forAll"}, nil
		}
		return nil, nil
	}
	if owner := ev.w.featureOwningType(f); !(owner != nil && owner.IsA("Usage")) && !(written && lo >= 1) {
		upper := "*"
		if written && hi >= 0 {
			upper = strconv.Itoa(hi)
		}
		return nil, &EvalError{Element: call, Unbound: true, Msg: fmt.Sprintf("%s (%s) has the multiplicity %d..%s and no instances of it are declared", ev.w.EffectiveName(f), QualifiedName(f), lo, upper)}
	}
	if short != "forAll" && short != "exists" {
		return nil, ev.fail(call, "%s of a collection of structures (%s) has no value to evaluate: only forAll and exists are", short, displayName(f))
	}
	if ev.alias == nil {
		ev.alias = map[*el]*el{}
	}
	old, had := ev.alias[param]
	ev.alias[param] = f
	defer func() {
		if had {
			ev.alias[param] = old
		} else {
			delete(ev.alias, param)
		}
	}()
	vs, err := ev.eval(body)
	if err != nil {
		return nil, err
	}
	if len(vs) != 1 {
		return nil, ev.fail(body, "the expression of %s must be one boolean", short)
	}
	if _, ok := vs[0].(bool); !ok {
		return nil, ev.fail(body, "the expression of %s must be a boolean", short)
	}
	return vs, nil
}
