// SPDX-License-Identifier: EPL-2.0

import assert from "node:assert/strict";
import * as path from "node:path";
import * as vscode from "vscode";
import type { Api } from "../src/extension.ts";
import type { Node } from "../src/libraryView.ts";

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

  await libraryFromGoToDefinition();
  await libraryView();
}

// Go to definition of a library type opens the read-only library document,
// and the server answers inside it.
async function libraryFromGoToDefinition(): Promise<void> {
  const garage = vscode.Uri.file(path.resolve(__dirname, "..", "..", "test", "fixture", "garage.sysml"));
  const doc = await vscode.workspace.openTextDocument(garage);
  await vscode.window.showTextDocument(doc);
  const at = new vscode.Position(1, doc.lineAt(1).text.indexOf("Part;") + 1);
  const defs = await until("a definition in the library", async () => {
    const d = await vscode.commands.executeCommand<Array<vscode.Location | vscode.LocationLink>>(
      "vscode.executeDefinitionProvider", garage, at);
    return d.length > 0 ? d : undefined;
  });
  const target = "uri" in defs[0] ? defs[0].uri : defs[0].targetUri;
  assert.equal(target.scheme, "sysml-library");
  assert.match(target.path, /Systems Library\/Parts\.sysml$/);

  const lib = await vscode.workspace.openTextDocument(target);
  assert.equal(lib.languageId, "sysml");
  const line = lib.getText().split("\n").findIndex((l) => l.includes("part def Part"));
  assert.ok(line >= 0, "Parts.sysml has no part def Part");
  const col = lib.lineAt(line).text.indexOf("part def Part") + 10;
  const hovers = await vscode.commands.executeCommand<vscode.Hover[]>(
    "vscode.executeHoverProvider", target, new vscode.Position(line, col));
  const text = hovers.flatMap((h) => h.contents.map((c) => (typeof c === "string" ? c : c.value))).join("\n");
  assert.match(text, /Parts::Part/);

  // library and example documents are read-only: the editor shows them locked,
  // and nothing can be written to them
  assert.equal(vscode.workspace.fs.isWritableFileSystem("sysml-library"), false);
  assert.equal(vscode.workspace.fs.isWritableFileSystem("sysml-example"), false);
  await assert.rejects(Promise.resolve(vscode.workspace.fs.writeFile(target, new Uint8Array([120]))));
}

async function libraryView(): Promise<void> {
  const ext = vscode.extensions.getExtension<Api>("quality-connected.sysml-v2-language-support");
  assert.ok(ext, "the extension is not loaded");
  const view = ext.exports.libraryView;
  const label = (n: Node) => {
    const l = view.getTreeItem(n).label;
    return typeof l === "string" ? l : l?.label;
  };
  const roots = await view.getChildren();
  assert.deepEqual(roots.map(label), ["Standard Library", "Examples"]);

  const top = await view.getChildren(roots[0]);
  assert.deepEqual(top.map(label), ["Domain Libraries", "Kernel Libraries", "Systems Library"]);
  const systems = await view.getChildren(top[2]);
  const parts = systems.find((n) => label(n) === "Parts.sysml");
  assert.ok(parts, `Parts.sysml not among ${systems.map(label).join(", ")}`);
  const [pkg] = await view.getChildren(parts);
  assert.equal(label(pkg), "Parts");
  const members = (await view.getChildren(pkg)).map(label);
  assert.ok(members.includes("Part"), `Parts has ${members.join(", ")}`);
  assert.ok(!members.includes("parts"), "the usage parts is listed among the declarations");

  const examples = await view.getChildren(roots[1]);
  assert.deepEqual(examples.map(label), ["Requirements.sysml", "Vehicle.sysml"]);
  const open = view.getTreeItem(examples[1]).command;
  assert.ok(open?.arguments, "an example has no command");
  const uri = open.arguments[0] as vscode.Uri;
  assert.equal(uri.scheme, "sysml-example");
  const doc = await vscode.workspace.openTextDocument(uri);
  assert.equal(doc.languageId, "sysml");
  assert.match(doc.getText(), /package VehicleExample/);
  const line = doc.getText().split("\n").findIndex((l) => l.includes("part engine : Engine"));
  const hovers = await until("hover in an example", async () => {
    const h = await vscode.commands.executeCommand<vscode.Hover[]>(
      "vscode.executeHoverProvider", uri, new vscode.Position(line, doc.lineAt(line).text.indexOf("Engine;") + 1));
    return h.length > 0 ? h : undefined;
  });
  const text = hovers.flatMap((h) => h.contents.map((c) => (typeof c === "string" ? c : c.value))).join("\n");
  assert.match(text, /VehicleExample::Engine/);
}

async function until<T>(what: string, probe: () => T | undefined | Promise<T | undefined>, ms = 60_000): Promise<T> {
  const deadline = Date.now() + ms;
  for (;;) {
    const got = await probe();
    if (got !== undefined) {
      return got;
    }
    if (Date.now() > deadline) {
      throw new Error(`timed out waiting for ${what}`);
    }
    await new Promise((r) => setTimeout(r, 200));
  }
}
