// SPDX-License-Identifier: EPL-2.0

import assert from "node:assert/strict";
import { test } from "node:test";
import { declarations, folderTree, type Symbol } from "./tree.ts";

test("files are arranged in folders by their paths", () => {
  const paths = [
    "Kernel Libraries/Kernel Semantic Library/Base.kerml",
    "Kernel Libraries/Kernel Semantic Library/Links.kerml",
    "Systems Library/Parts.sysml",
    "Top.sysml",
  ];
  const root = folderTree(paths, (p) => p);
  assert.deepEqual(root.files, ["Top.sysml"]);
  assert.deepEqual(root.folders.map((f) => f.name), ["Kernel Libraries", "Systems Library"]);
  const semantic = root.folders[0].folders[0];
  assert.equal(semantic.name, "Kernel Semantic Library");
  assert.deepEqual(semantic.files, paths.slice(0, 2));
  assert.deepEqual(root.folders[1].files, ["Systems Library/Parts.sysml"]);
});

const at = { start: { line: 0, character: 0 }, end: { line: 0, character: 1 } };
const sym = (name: string, kind: number, children: Symbol[] = []): Symbol => ({
  name, kind, range: at, selectionRange: at, children,
});

test("the outline keeps packages and definitions and drops usages", () => {
  const outline = [
    sym("Parts", 4, [
      sym("Part", 5, [sym("ownedPorts", 8), sym("mass", 7)]),
      sym("parts", 8),
      sym("PortKind", 10, [sym("in", 22)]),
    ]),
  ];
  const kept = declarations(outline);
  assert.deepEqual(kept.map((s) => s.name), ["Parts"]);
  assert.deepEqual(kept[0].children?.map((s) => s.name), ["Part", "PortKind"]);
  assert.deepEqual(kept[0].children?.[0].children, []);
  assert.deepEqual(kept[0].children?.[1].children, []);
});
