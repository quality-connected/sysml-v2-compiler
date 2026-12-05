// SPDX-License-Identifier: EPL-2.0

// Benchcompare compares the benchmarks of the working tree with those of
// another commit.
//
//	go run ./tools/benchcompare [base]    (default: origin/main)
//
// Both are measured on this machine, in alternating runs, and the medians are
// compared. It exits 1 if a benchmark got slower or hungrier than its limit.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var packages = []string{"sysml", "internal/syntax"}

const runs = 6

// limits is the largest ratio of new to old allowed for each unit. Time varies
// from run to run, more on a shared CI runner; allocation hardly does.
var limits = map[string]float64{"ns/op": 1.25, "B/op": 1.10, "allocs/op": 1.10}

type key struct{ name, unit string }

type results map[key][]float64

var procs = regexp.MustCompile(`-\d+$`)

// add records the measurements in the output of a package's benchmarks.
func (r results) add(pkg, output string) {
	for line := range strings.Lines(output) {
		f := strings.Fields(line)
		if len(f) < 4 || !strings.HasPrefix(f[0], "Benchmark") {
			continue
		}
		name := pkg + " " + procs.ReplaceAllString(f[0], "")
		for i := 2; i+1 < len(f); i += 2 {
			if v, err := strconv.ParseFloat(f[i], 64); err == nil && limits[f[i+1]] != 0 {
				k := key{name, f[i+1]}
				r[k] = append(r[k], v)
			}
		}
	}
}

func median(v []float64) float64 {
	s := slices.Sorted(slices.Values(v))
	return (s[(len(s)-1)/2] + s[len(s)/2]) / 2
}

// report writes the comparison and tells whether every benchmark is within
// its limits.
func report(w io.Writer, old, now results) bool {
	var keys []key
	for k := range old {
		keys = append(keys, k)
	}
	for k := range now {
		if old[k] == nil {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b key) int {
		return strings.Compare(a.name+" "+a.unit, b.name+" "+b.unit)
	})
	ok := true
	fmt.Fprintf(w, "%-45s %-10s %14s %14s %8s\n", "benchmark", "unit", "base", "now", "change")
	for _, k := range keys {
		fmt.Fprintf(w, "%-45s %-10s ", k.name, k.unit)
		switch {
		case now[k] == nil:
			fmt.Fprintln(w, "removed")
		case old[k] == nil:
			fmt.Fprintln(w, "new")
		default:
			before, after := median(old[k]), median(now[k])
			ratio := 1.0
			if before != 0 {
				ratio = after / before
			}
			fmt.Fprintf(w, "%14.0f %14.0f %+7.1f%%", before, after, (ratio-1)*100)
			if ratio > limits[k.unit] {
				ok = false
				fmt.Fprintf(w, "  over the %.0f%% limit", (limits[k.unit]-1)*100)
			}
			fmt.Fprintln(w)
		}
	}
	return ok
}

func command(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Stderr = dir, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

type binary struct{ pkg, path, dir string }

// build compiles the test binary of each package the tree has.
func build(tree, out string) ([]binary, error) {
	var built []binary
	for _, pkg := range packages {
		dir := filepath.Join(tree, pkg)
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			continue
		}
		path := filepath.Join(out, strings.ReplaceAll(pkg, "/", "-")+".test")
		if _, err := command(tree, "go", "test", "-c", "-o", path, "./"+pkg); err != nil {
			return nil, err
		}
		built = append(built, binary{pkg, path, dir})
	}
	return built, nil
}

// measure runs each binary's benchmarks, in the directory of its package.
func measure(built []binary, r results) error {
	for _, b := range built {
		out, err := command(b.dir, b.path, "-test.run=^$", "-test.bench=.", "-test.benchmem")
		if err != nil {
			return err
		}
		r.add(b.pkg, out)
	}
	return nil
}

func compare(base string, w io.Writer) (ok bool, err error) {
	out, err := command(".", "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return false, err
	}
	root := strings.TrimSpace(out)
	temp, err := os.MkdirTemp("", "benchcompare")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(temp)
	tree := filepath.Join(temp, "base")
	if _, err := command(root, "git", "worktree", "add", "--quiet", "--detach", tree, base); err != nil {
		return false, err
	}
	defer func() {
		_, e := command(root, "git", "worktree", "remove", "--force", tree)
		err = errors.Join(err, e)
	}()
	oldDir, newDir := filepath.Join(temp, "old"), filepath.Join(temp, "new")
	if err := errors.Join(os.Mkdir(oldDir, 0o700), os.Mkdir(newDir, 0o700)); err != nil {
		return false, err
	}
	oldBuilt, err := build(tree, oldDir)
	if err != nil {
		return false, err
	}
	newBuilt, err := build(root, newDir)
	if err != nil {
		return false, err
	}
	old, now := results{}, results{}
	for range runs {
		if err := errors.Join(measure(oldBuilt, old), measure(newBuilt, now)); err != nil {
			return false, err
		}
	}
	if len(now) == 0 {
		return false, errors.New("no benchmarks ran")
	}
	return report(w, old, now), nil
}

func main() {
	base := "origin/main"
	if len(os.Args) > 1 {
		base = os.Args[1]
	}
	ok, err := compare(base, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "benchcompare:", err)
		os.Exit(1)
	}
	if !ok {
		os.Exit(1)
	}
}
