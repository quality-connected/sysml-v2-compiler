// SPDX-License-Identifier: EPL-2.0

// Helpers for the library view that do not need VS Code, so they can be tested
// on their own.

// A folder of files, built from their paths.
export interface Folder<F> {
  name: string;
  folders: Folder<F>[];
  files: F[];
}

// folderTree arranges items into folders by their slash-separated paths, in the
// order given, with folders before files at each level.
export function folderTree<F>(items: F[], pathOf: (f: F) => string): Folder<F> {
  const root: Folder<F> = { name: "", folders: [], files: [] };
  for (const item of items) {
    const parts = pathOf(item).split("/");
    let at = root;
    for (const name of parts.slice(0, -1)) {
      let next = at.folders.find((f) => f.name === name);
      if (!next) {
        next = { name, folders: [], files: [] };
        at.folders.push(next);
      }
      at = next;
    }
    at.files.push(item);
  }
  return root;
}

// The LSP symbol kinds the server gives usages: features and enumeration values.
const usageKinds = new Set([7 /* Property */, 8 /* Field */, 13 /* Variable */, 22 /* EnumMember */]);

// A document symbol as the server sends it.
export interface Symbol {
  name: string;
  detail?: string;
  kind: number;
  range: Range;
  selectionRange: Range;
  children?: Symbol[];
}

export interface Range {
  start: { line: number; character: number };
  end: { line: number; character: number };
}

// declarations keeps the packages and definitions of an outline, and drops
// the usages: the library view shows what a model can use, not every feature.
export function declarations(symbols: Symbol[]): Symbol[] {
  return symbols
    .filter((s) => !usageKinds.has(s.kind))
    .map((s) => ({ ...s, children: declarations(s.children ?? []) }));
}

// The codicon for a symbol kind.
export function iconFor(kind: number): string {
  switch (kind) {
    case 3:
    case 4:
      return "symbol-namespace";
    case 10:
      return "symbol-enum";
    case 11:
      return "symbol-interface";
    case 12:
      return "symbol-method";
    default:
      return "symbol-class";
  }
}
