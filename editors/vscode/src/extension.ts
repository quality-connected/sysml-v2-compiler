// SPDX-License-Identifier: EPL-2.0

import * as fs from "node:fs";
import * as path from "node:path";
import * as vscode from "vscode";
import { LanguageClient, type LanguageClientOptions, type ServerOptions } from "vscode-languageclient/node";
import { exampleScheme, exampleText, libraryScheme, libraryText, LibraryView, ReadOnlyFiles } from "./libraryView.ts";
import { chooseServer } from "./server.ts";

let client: LanguageClient | undefined;
// ready settles when the client has started, or failed to: what the library
// view and documents wait for.
let ready: Promise<LanguageClient | undefined> = Promise.resolve(undefined);
let output: vscode.LogOutputChannel | undefined;
let view: LibraryView | undefined;

// The extension's API, for its tests.
export interface Api {
  libraryView: LibraryView;
}

export async function activate(context: vscode.ExtensionContext): Promise<Api> {
  output = vscode.window.createOutputChannel("SysML Language Server", { log: true });
  const examples = path.join(context.extensionPath, "examples");
  const current = () => ready;
  view = new LibraryView(current, examples);
  context.subscriptions.push(
    output,
    vscode.workspace.registerFileSystemProvider(libraryScheme, new ReadOnlyFiles((uri) => libraryText(current, uri)), {
      isReadonly: true,
      isCaseSensitive: true,
    }),
    vscode.workspace.registerFileSystemProvider(exampleScheme, new ReadOnlyFiles(async (uri) => exampleText(examples, uri)), {
      isReadonly: true,
      isCaseSensitive: true,
    }),
    vscode.window.createTreeView("sysml.library", { treeDataProvider: view, showCollapseAll: true }),
    vscode.commands.registerCommand("sysml.restartServer", () => restart(context)),
    vscode.workspace.onDidChangeConfiguration((e) => {
      if (e.affectsConfiguration("sysml.server.path")) {
        void restart(context);
      }
    }),
  );
  await start(context);
  return { libraryView: view };
}

export async function deactivate(): Promise<void> {
  await stop();
}

async function start(context: vscode.ExtensionContext): Promise<void> {
  const configured = vscode.workspace.getConfiguration("sysml").get<string>("server.path");
  const server = chooseServer(configured, context.extensionPath, process.platform, process.arch, fs.existsSync);
  output?.info(`Starting ${server.command} (${server.source})`);

  // The standard library's files are read from the server under the
  // sysml-library scheme, so go to definition and the library view open the
  // same read-only documents.
  const serverOptions: ServerOptions = { command: server.command, args: ["-virtual-library"] };
  const languages = ["sysml", "kerml"];
  const schemes = ["file", "untitled", libraryScheme, exampleScheme];
  const clientOptions: LanguageClientOptions = {
    documentSelector: schemes.flatMap((scheme) => languages.map((language) => ({ scheme, language }))),
    outputChannel: output,
  };

  const next = new LanguageClient("sysml", "SysML Language Server", serverOptions, clientOptions);
  ready = (async () => {
    try {
      await next.start();
      client = next;
      return next;
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      output?.error(`The language server did not start: ${message}`);
      void vscode.window
        .showErrorMessage(`SysML: could not start the language server (${server.command}): ${message}`, "Open Settings")
        .then((choice) => {
          if (choice === "Open Settings") {
            void vscode.commands.executeCommand("workbench.action.openSettings", "sysml.server.path");
          }
        });
      return undefined;
    }
  })();
  await ready;
  view?.refresh();
}

async function stop(): Promise<void> {
  const current = client;
  client = undefined;
  ready = Promise.resolve(undefined);
  if (current?.needsStop()) {
    await current.stop();
  }
}

async function restart(context: vscode.ExtensionContext): Promise<void> {
  await stop();
  await start(context);
}
