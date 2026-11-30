// SPDX-License-Identifier: EPL-2.0

import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { runTests } from "@vscode/test-electron";

// Runs the tests in suite.ts inside VS Code, with this extension loaded and no
// others. VSCODE_EXECUTABLE names an installed VS Code to use instead of
// downloading one.
async function main(): Promise<void> {
  // A terminal inside VS Code sets this, which would start the editor as plain Node.
  delete process.env.ELECTRON_RUN_AS_NODE;
  const root = path.resolve(__dirname, "..", "..");
  const scratch = fs.mkdtempSync(path.join(os.tmpdir(), "sysml-vscode-test-"));
  try {
    await runTests({
      extensionDevelopmentPath: root,
      extensionTestsPath: path.join(root, "out", "test", "suite.js"),
      vscodeExecutablePath: process.env.VSCODE_EXECUTABLE || undefined,
      launchArgs: [
        path.join(root, "test", "fixture"),
        "--disable-extensions",
        `--user-data-dir=${path.join(scratch, "user")}`,
        `--extensions-dir=${path.join(scratch, "extensions")}`,
      ],
    });
  } finally {
    fs.rmSync(scratch, { recursive: true, force: true });
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
