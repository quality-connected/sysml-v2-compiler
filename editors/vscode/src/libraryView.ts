// SPDX-License-Identifier: EPL-2.0

import * as fs from "node:fs";
import * as path from "node:path";
import * as vscode from "vscode";
import type { LanguageClient } from "vscode-languageclient/node";
import { declarations, folderTree, iconFor, type Folder, type Symbol } from "./tree.ts";

// The URI schemes of the read-only documents the view opens.
export const libraryScheme = "sysml-library";
export const exampleScheme = "sysml-example";

// A file the view lists: a standard library file, which the server serves, or
// an example bundled with the extension.
interface FileEntry {
  path: string;
  uri: string;
  source: "library" | "example";
}

export type Node =
  | { kind: "root"; source: "library" | "example"; label: string }
  | { kind: "folder"; folder: Folder<FileEntry> }
  | { kind: "file"; file: FileEntry }
  | { kind: "symbol"; uri: string; symbol: Symbol };

// LibraryView is the tree of the standard library and the examples.
export class LibraryView implements vscode.TreeDataProvider<Node> {
  private readonly changed = new vscode.EventEmitter<Node | undefined>();
  readonly onDidChangeTreeData = this.changed.event;
  private libraryFiles: Promise<FileEntry[]> | undefined;

  constructor(
    private readonly client: () => Promise<LanguageClient | undefined>,
    private readonly examplesDir: string,
  ) {}

  // refresh forgets what was asked of the server, after it restarts.
  refresh(): void {
    this.libraryFiles = undefined;
    this.changed.fire(undefined);
  }

  getTreeItem(node: Node): vscode.TreeItem {
    switch (node.kind) {
      case "root": {
        const item = new vscode.TreeItem(node.label, vscode.TreeItemCollapsibleState.Collapsed);
        item.iconPath = new vscode.ThemeIcon(node.source === "library" ? "library" : "book");
        return item;
      }
      case "folder": {
        const item = new vscode.TreeItem(node.folder.name, vscode.TreeItemCollapsibleState.Collapsed);
        item.iconPath = vscode.ThemeIcon.Folder;
        return item;
      }
      case "file": {
        const uri = vscode.Uri.parse(node.file.uri);
        // examples are opened whole; library files expand into their declarations
        const state = node.file.source === "library"
          ? vscode.TreeItemCollapsibleState.Collapsed
          : vscode.TreeItemCollapsibleState.None;
        const item = new vscode.TreeItem(path.posix.basename(node.file.path), state);
        item.resourceUri = uri;
        item.tooltip = node.file.path;
        item.command = { command: "vscode.open", title: "Open", arguments: [uri] };
        return item;
      }
      case "symbol": {
        const s = node.symbol;
        const item = new vscode.TreeItem(
          s.name,
          s.children && s.children.length > 0 ? vscode.TreeItemCollapsibleState.Collapsed : vscode.TreeItemCollapsibleState.None,
        );
        item.description = s.detail;
        item.iconPath = new vscode.ThemeIcon(iconFor(s.kind));
        const r = s.selectionRange;
        const selection = new vscode.Range(r.start.line, r.start.character, r.end.line, r.end.character);
        item.command = {
          command: "vscode.open",
          title: "Open",
          arguments: [vscode.Uri.parse(node.uri), { selection, preview: true }],
        };
        return item;
      }
    }
  }

  async getChildren(node?: Node): Promise<Node[]> {
    if (!node) {
      return [
        { kind: "root", source: "library", label: "Standard Library" },
        { kind: "root", source: "example", label: "Examples" },
      ];
    }
    switch (node.kind) {
      case "root": {
        const files = node.source === "library" ? await this.library() : this.examples();
        return this.folderChildren(folderTree(files, (f) => f.path));
      }
      case "folder":
        return this.folderChildren(node.folder);
      case "file":
        return node.file.source === "library" ? this.outline(node.file.uri) : [];
      case "symbol":
        return (node.symbol.children ?? []).map((symbol) => ({ kind: "symbol", uri: node.uri, symbol }));
    }
  }

  private folderChildren(folder: Folder<FileEntry>): Node[] {
    return [
      ...folder.folders.map((f): Node => ({ kind: "folder", folder: f })),
      ...folder.files.map((file): Node => ({ kind: "file", file })),
    ];
  }

  private library(): Promise<FileEntry[]> {
    this.libraryFiles ??= (async () => {
      const client = await this.client();
      if (!client) {
        return [];
      }
      const files = await client.sendRequest<Array<{ path: string; uri: string }>>("sysml/libraryFiles", {});
      return files.map((f) => ({ ...f, source: "library" as const }));
    })();
    return this.libraryFiles;
  }

  // examples lists the model files bundled under examples/, in path order.
  examples(): FileEntry[] {
    const out: FileEntry[] = [];
    const walk = (dir: string, rel: string) => {
      let names: string[];
      try {
        names = fs.readdirSync(dir).sort();
      } catch {
        return;
      }
      for (const name of names) {
        const full = path.join(dir, name);
        const relPath = rel ? `${rel}/${name}` : name;
        if (fs.statSync(full).isDirectory()) {
          walk(full, relPath);
        } else if (/\.(sysml|kerml)$/.test(name)) {
          out.push({ path: relPath, uri: vscode.Uri.from({ scheme: exampleScheme, path: `/${relPath}` }).toString(), source: "example" });
        }
      }
    };
    walk(this.examplesDir, "");
    return out;
  }

  private async outline(uri: string): Promise<Node[]> {
    const client = await this.client();
    if (!client) {
      return [];
    }
    const symbols = await client.sendRequest<Symbol[] | null>("textDocument/documentSymbol", { textDocument: { uri } });
    return declarations(symbols ?? []).map((symbol) => ({ kind: "symbol", uri, symbol }));
  }
}

// ReadOnlyFiles serves documents under a scheme of their own, read-only: the
// editor shows a lock and refuses edits.
export class ReadOnlyFiles implements vscode.FileSystemProvider {
  private readonly never = new vscode.EventEmitter<vscode.FileChangeEvent[]>();
  readonly onDidChangeFile = this.never.event;

  constructor(private readonly read: (uri: vscode.Uri) => Promise<string>) {}

  async stat(uri: vscode.Uri): Promise<vscode.FileStat> {
    const size = Buffer.byteLength(await this.text(uri), "utf8");
    return { type: vscode.FileType.File, ctime: 0, mtime: 0, size, permissions: vscode.FilePermission.Readonly };
  }

  async readFile(uri: vscode.Uri): Promise<Uint8Array> {
    return Buffer.from(await this.text(uri), "utf8");
  }

  private async text(uri: vscode.Uri): Promise<string> {
    try {
      return await this.read(uri);
    } catch (err) {
      throw vscode.FileSystemError.FileNotFound(uri);
    }
  }

  watch(): vscode.Disposable {
    return new vscode.Disposable(() => {});
  }
  readDirectory(): [string, vscode.FileType][] {
    return [];
  }
  createDirectory(uri: vscode.Uri): void {
    throw vscode.FileSystemError.NoPermissions(uri);
  }
  writeFile(uri: vscode.Uri): void {
    throw vscode.FileSystemError.NoPermissions(uri);
  }
  delete(uri: vscode.Uri): void {
    throw vscode.FileSystemError.NoPermissions(uri);
  }
  rename(uri: vscode.Uri): void {
    throw vscode.FileSystemError.NoPermissions(uri);
  }
}

// libraryText is the text of a standard library file, which the server holds,
// under the sysml-library scheme go to definition uses.
export async function libraryText(client: () => Promise<LanguageClient | undefined>, uri: vscode.Uri): Promise<string> {
  const c = await client();
  if (!c) {
    throw new Error("the SysML language server is not running");
  }
  const reply = await c.sendRequest<{ text: string }>("sysml/libraryFile", { uri: uri.toString() });
  return reply.text;
}

// exampleText is the text of an example bundled under examples/.
export function exampleText(examplesDir: string, uri: vscode.Uri): string {
  const rel = path.normalize(uri.path).replace(/^[/\\]+/, "");
  const full = path.join(examplesDir, rel);
  if (!full.startsWith(examplesDir + path.sep)) {
    throw new Error(`${uri.toString()} is not an example`);
  }
  return fs.readFileSync(full, "utf8");
}
