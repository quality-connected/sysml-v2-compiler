// SPDX-License-Identifier: EPL-2.0

import assert from "node:assert/strict";
import { test } from "node:test";
import { bundledPath, chooseServer } from "./server.ts";

const nothing = () => false;

test("a configured path wins, even when a bundled server exists", () => {
  const got = chooseServer("/opt/sysml-lsp", "/ext", "linux", "x64", () => true);
  assert.deepEqual(got, { command: "/opt/sysml-lsp", source: "setting" });
});

test("a blank setting counts as unset", () => {
  assert.equal(chooseServer("   ", "/ext", "linux", "x64", nothing).source, "path");
});

test("the bundled server is used when it is there", () => {
  const want = bundledPath("/ext", "darwin", "arm64");
  const got = chooseServer(undefined, "/ext", "darwin", "arm64", (f) => f === want);
  assert.deepEqual(got, { command: want, source: "bundled" });
});

test("otherwise sysml-lsp is looked up on the PATH", () => {
  assert.deepEqual(chooseServer("", "/ext", "linux", "arm64", nothing), {
    command: "sysml-lsp",
    source: "path",
  });
});

test("the Windows server has an .exe name and every platform its own folder", () => {
  assert.match(bundledPath("/ext", "win32", "x64"), /server[\\/]win32-x64[\\/]sysml-lsp\.exe$/);
  assert.match(bundledPath("/ext", "linux", "x64"), /server\/linux-x64\/sysml-lsp$/);
});
