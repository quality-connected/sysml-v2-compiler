// SPDX-License-Identifier: EPL-2.0

package semantics

import "github.com/quality-connected/sysml-v2-compiler/internal/model"

// One element's references can take a long time to resolve in a large
// workspace, since finding a name can resolve many others on the way. Asking
// between elements whether to stop is then not enough, so it is also asked
// each time a reference is about to be resolved, and a request to stop unwinds
// from wherever that is.

// stopSignal is the panic that unwinds an interrupted resolution; it does not
// leave interruptible.
type stopSignal struct{}

// checkStop unwinds if the work in progress has been told to stop.
func (w *Workspace) checkStop() {
	if w.stop != nil && w.stop() {
		panic(stopSignal{})
	}
}

// interruptible runs fn, which checkStop may unwind once stop returns true, and
// reports whether it ran to the end. After an unwinding what had been computed
// is forgotten, since some of it was only half done.
func (w *Workspace) interruptible(stop func() bool, fn func()) (done bool) {
	if stop == nil || w.stop != nil {
		fn()
		return true
	}
	w.stop = stop
	defer func() {
		w.stop = nil
		if r := recover(); r != nil {
			if _, ok := r.(stopSignal); !ok {
				panic(r)
			}
			w.forgetComputed()
			done = false
		}
	}()
	fn()
	return true
}

// forgetComputed drops everything computed about the files, as if they had not
// been resolved.
func (w *Workspace) forgetComputed() {
	for _, root := range w.roots {
		if w.isLibrary(root) {
			continue
		}
		root.Walk(func(e *el) {
			for _, p := range e.Props {
				if ref, ok := p.Value.(*model.Ref); ok && ref.Name != "" {
					ref.Target = nil
				}
			}
		})
	}
	w.resetCaches()
}

// resetCaches empties every cache of the workspace.
func (w *Workspace) resetCaches() {
	fresh := NewWorkspace()
	w.memo, w.done, w.busy, w.effNames, w.libCache = fresh.memo, fresh.done, fresh.busy, fresh.effNames, fresh.libCache
	w.genMemo, w.nameMemo, w.specMemo, w.featsMemo, w.ownedIdx, w.materialized, w.relsMemo, w.featMemo = fresh.genMemo, fresh.nameMemo, fresh.specMemo, fresh.featsMemo, fresh.ownedIdx, fresh.materialized, fresh.relsMemo, fresh.featMemo
	w.snapshots, w.featBusy, w.implMemo, w.implBusy, w.chains, w.chainOf = fresh.snapshots, fresh.featBusy, fresh.implMemo, fresh.implBusy, fresh.chains, fresh.chainOf
	w.naming = 0
	w.metaIndex, w.rootIdx, w.quantityIndex, w.userQuantityIndex = nil, nil, nil, nil
}
