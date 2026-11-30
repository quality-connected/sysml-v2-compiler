// SPDX-License-Identifier: EPL-2.0

import assert from "node:assert/strict";
import * as path from "node:path";
import * as vscode from "vscode";

// Runs inside VS Code. The extension must have started the bundled (or
// configured) server and be talking to it.
export async function run(): Promise<void> {
  const file = vscode.Uri.file(path.resolve(__dirname, "..", "..", "test", "fixture", "fleet.sysml"));
  const doc = await vscode.workspace.openTextDocument(file);
  await vscode.window.showTextDocument(doc);
  assert.equal(doc.languageId, "sysml");

  const diagnostics = await until("a diagnostic", () => {
    const found = vscode.languages.getDiagnostics(file);
    return found.length > 0 ? found : undefined;
  });
  assert.equal(diagnostics.length, 1, JSON.stringify(diagnostics.map((d) => d.message)));
  assert.match(diagnostics[0].message, /Missing/);
  assert.equal(diagnostics[0].range.start.line, 3);

  // hauler : Truck  -- hover and go to definition on Truck
  const at = new vscode.Position(2, doc.lineAt(2).text.indexOf("Truck") + 1);
  const hovers = await vscode.commands.executeCommand<vscode.Hover[]>("vscode.executeHoverProvider", file, at);
  const text = hovers.flatMap((h) => h.contents.map((c) => (typeof c === "string" ? c : c.value))).join("\n");
  assert.match(text, /Truck/);

  const defs = await vscode.commands.executeCommand<Array<vscode.Location | vscode.LocationLink>>(
    "vscode.executeDefinitionProvider", file, at);
  assert.ok(defs.length > 0, "no definition");
  const target = "uri" in defs[0] ? defs[0].range : defs[0].targetRange;
  assert.equal(target.start.line, 1);

  const symbols = await vscode.commands.executeCommand<vscode.DocumentSymbol[]>(
    "vscode.executeDocumentSymbolProvider", file);
  assert.equal(symbols[0]?.name, "Fleet");
}

async function until<T>(what: string, probe: () => T | undefined, ms = 60_000): Promise<T> {
  const deadline = Date.now() + ms;
  for (;;) {
    const got = probe();
    if (got !== undefined) {
      return got;
    }
    if (Date.now() > deadline) {
      throw new Error(`timed out waiting for ${what}`);
    }
    await new Promise((r) => setTimeout(r, 200));
  }
}
