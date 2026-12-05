#!/usr/bin/env python3
# SPDX-License-Identifier: EPL-2.0
"""Compare the benchmarks of the working tree with those of another commit.

Usage: tools/compare-benchmarks.py [base]    (default: origin/main)

Both are measured on this machine, in alternating runs, and the medians are
compared. It exits 1 if a benchmark got slower or hungrier than its limit.
"""

import os
import re
import statistics
import subprocess
import sys
import tempfile

PACKAGES = ["sysml", "internal/syntax"]
RUNS = 6
# The largest ratio of new to old allowed. Time varies from run to run, more on
# a shared CI runner; allocation hardly does.
LIMITS = {"ns/op": 1.25, "B/op": 1.10, "allocs/op": 1.10}


def run(args, cwd):
    return subprocess.run(args, cwd=cwd, check=True, stdout=subprocess.PIPE, text=True).stdout


def build(tree, out):
    """Compile each package's test binary, returning (binary, directory)."""
    built = {}
    for package in PACKAGES:
        directory = os.path.join(tree, package)
        if os.path.isdir(directory):
            binary = os.path.join(out, package.replace("/", "-") + ".test")
            run(["go", "test", "-c", "-o", binary, "./" + package], tree)
            built[package] = (binary, directory)
    return built


def measure(built, results):
    for package, (binary, directory) in built.items():
        output = run([binary, "-test.run=^$", "-test.bench=.", "-test.benchmem"], directory)
        for line in output.splitlines():
            fields = line.split()
            if len(fields) < 4 or not fields[0].startswith("Benchmark"):
                continue
            name = package + " " + re.sub(r"-\d+$", "", fields[0])
            for value, unit in zip(fields[2::2], fields[3::2]):
                if unit in LIMITS:
                    results.setdefault((name, unit), []).append(float(value))


def main():
    base = sys.argv[1] if len(sys.argv) > 1 else "origin/main"
    root = run(["git", "rev-parse", "--show-toplevel"], ".").strip()
    with tempfile.TemporaryDirectory() as temp:
        tree = os.path.join(temp, "base")
        run(["git", "worktree", "add", "--quiet", "--detach", tree, base], root)
        try:
            os.mkdir(os.path.join(temp, "old"))
            os.mkdir(os.path.join(temp, "new"))
            old_built = build(tree, os.path.join(temp, "old"))
            new_built = build(root, os.path.join(temp, "new"))
            old, new = {}, {}
            for _ in range(RUNS):
                measure(old_built, old)
                measure(new_built, new)
        finally:
            run(["git", "worktree", "remove", "--force", tree], root)

    failed = False
    print(f"{'benchmark':45} {'unit':10} {'base':>14} {'now':>14} {'change':>8}")
    for key in sorted(old.keys() | new.keys()):
        name, unit = key
        if key not in new:
            print(f"{name:45} {unit:10} removed")
            continue
        if key not in old:
            print(f"{name:45} {unit:10} new")
            continue
        before, after = statistics.median(old[key]), statistics.median(new[key])
        ratio = after / before if before else 1.0
        over = ratio > LIMITS[unit]
        failed = failed or over
        print(f"{name:45} {unit:10} {before:14.0f} {after:14.0f} {ratio - 1:+8.1%}"
              + (f"  over the {LIMITS[unit] - 1:.0%} limit" if over else ""))
    if not new:
        sys.exit("no benchmarks ran")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
