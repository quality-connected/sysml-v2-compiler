// SPDX-License-Identifier: EPL-2.0

import * as fs from "node:fs";
import * as path from "node:path";
import * as vscode from "vscode";
import { LanguageClient, type LanguageClientOptions, type ServerOptions } from "vscode-languageclient/node";
import { chooseServer } from "./server.ts";

let client: LanguageClient | undefined;
let output: vscode.LogOutputChannel | undefined;

export async function activate(context: vscode.ExtensionContext): Promise<void> {
  output = vscode.window.createOutputChannel("SysML Language Server", { log: true });
  context.subscriptions.push(
    output,
    vscode.commands.registerCommand("sysml.restartServer", () => restart(context)),
    vscode.workspace.onDidChangeConfiguration((e) => {
      if (e.affectsConfiguration("sysml.server.path")) {
        void restart(context);
      }
    }),
  );
  await start(context);
}

export async function deactivate(): Promise<void> {
  await stop();
}

async function start(context: vscode.ExtensionContext): Promise<void> {
  const configured = vscode.workspace.getConfiguration("sysml").get<string>("server.path");
  const server = chooseServer(configured, context.extensionPath, process.platform, process.arch, fs.existsSync);
  output?.info(`Starting ${server.command} (${server.source})`);

  // The standard library files that go to definition opens are written here,
  // under the extension's own storage rather than the user's cache directory.
  const library = path.join(context.globalStorageUri.fsPath, "library");
  const serverOptions: ServerOptions = { command: server.command, args: ["-library-cache", library] };
  const clientOptions: LanguageClientOptions = {
    documentSelector: [
      { scheme: "file", language: "sysml" },
      { scheme: "file", language: "kerml" },
      { scheme: "untitled", language: "sysml" },
      { scheme: "untitled", language: "kerml" },
    ],
    outputChannel: output,
  };

  const next = new LanguageClient("sysml", "SysML Language Server", serverOptions, clientOptions);
  try {
    await next.start();
    client = next;
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    output?.error(`The language server did not start: ${message}`);
    const choice = await vscode.window.showErrorMessage(
      `SysML: could not start the language server (${server.command}): ${message}`,
      "Open Settings",
    );
    if (choice === "Open Settings") {
      await vscode.commands.executeCommand("workbench.action.openSettings", "sysml.server.path");
    }
  }
}

async function stop(): Promise<void> {
  const current = client;
  client = undefined;
  if (current?.needsStop()) {
    await current.stop();
  }
}

async function restart(context: vscode.ExtensionContext): Promise<void> {
  await stop();
  await start(context);
}
