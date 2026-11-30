// SPDX-License-Identifier: EPL-2.0

import * as path from "node:path";

// Where the language server executable is: the user's setting, the copy
// bundled in the extension for this platform, or sysml-lsp on the PATH.
export interface ServerChoice {
  command: string;
  source: "setting" | "bundled" | "path";
}

// bundledPath is where the build puts the server for a platform, named as Node
// names them (process.platform and process.arch).
export function bundledPath(extensionPath: string, platform: string, arch: string): string {
  const exe = platform === "win32" ? "sysml-lsp.exe" : "sysml-lsp";
  return path.join(extensionPath, "server", `${platform}-${arch}`, exe);
}

export function chooseServer(
  configured: string | undefined,
  extensionPath: string,
  platform: string,
  arch: string,
  exists: (file: string) => boolean,
): ServerChoice {
  const set = configured?.trim();
  if (set) {
    return { command: set, source: "setting" };
  }
  const bundled = bundledPath(extensionPath, platform, arch);
  if (exists(bundled)) {
    return { command: bundled, source: "bundled" };
  }
  return { command: "sysml-lsp", source: "path" };
}
