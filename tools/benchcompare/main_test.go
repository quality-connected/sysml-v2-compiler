// SPDX-License-Identifier: EPL-2.0

package main

import (
	"strings"
	"testing"
)

func TestReportFailsOnlyPastALimit(t *testing.T) {
	read := func(line string) results {
		r := results{}
		r.add("p", "goos: linux\n"+line+"\nPASS\n")
		return r
	}
	old := read("BenchmarkX-8 3 100 ns/op 100 B/op 100 allocs/op")
	for _, tc := range []struct {
		name, now string
		ok        bool
		says      string
	}{
		{"at the limits", "BenchmarkX-4 3 125 ns/op 110 B/op 110 allocs/op", true, "+25.0%"},
		{"slower", "BenchmarkX-8 3 126 ns/op 100 B/op 100 allocs/op", false, "over the 25% limit"},
		{"more allocations", "BenchmarkX-8 3 100 ns/op 100 B/op 111 allocs/op", false, "over the 10% limit"},
		{"another benchmark", "BenchmarkY-8 3 900 ns/op", true, "removed"},
	} {
		var out strings.Builder
		if ok := report(&out, old, read(tc.now)); ok != tc.ok || !strings.Contains(out.String(), tc.says) {
			t.Errorf("%s: ok = %v, report:\n%s", tc.name, ok, out.String())
		}
	}
}

func TestMedian(t *testing.T) {
	if got := median([]float64{9, 1, 5}); got != 5 {
		t.Errorf("odd median = %v", got)
	}
	if got := median([]float64{4, 1, 2, 9}); got != 3 {
		t.Errorf("even median = %v", got)
	}
}
