# SysML v2 for VS Code

Language support for SysML v2 and KerML (`.sysml`, `.kerml`), from the
[sysml-v2-compiler](https://github.com/quality-connected/sysml-v2-compiler)
language server:

- diagnostics: syntax errors, unresolved names and constraint violations;
- hover, go to definition (into the standard library too), find references and
  rename;
- outline, workspace symbol search, and completion of names and keywords;
- syntax highlighting.

The server loads the `.sysml` and `.kerml` files under the workspace folders, so
names resolve across files; unsaved editor buffers take precedence. It skips
build output (`target`, `build`, `out`, `dist`, `node_modules`, dot-directories)
and loads at most 2000 files and 8 MiB. When it leaves files out it says so in
the *SysML Language Server* output channel.

## SysML Library view

The **SysML Library** view in the Explorer has two parts:

- **Standard Library**: the library's folders and files, as the server holds
  them. A file expands into its packages and definitions (not their features);
  clicking one opens the file there.
- **Examples**: small models bundled with the extension (see `examples/`).

Library files and examples open read-only, with highlighting, hover and go to
definition. Go to definition into the library opens the same documents, so a
file is never open twice.

## Settings

| Setting | |
|---|---|
| `sysml.server.path` | Path to the `sysml-lsp` executable. Empty uses the one bundled with the extension, then `sysml-lsp` on the `PATH`. |

The command **SysML: Restart Language Server** restarts the server. Its output
is in the *SysML Language Server* output channel.

## Development

```
cd editors/vscode
npm install
scripts/build-server.sh        # builds the server into server/<platform>-<arch>/
npm run build                  # bundles the extension into out/
npm test                       # unit tests
npm run test:integration       # starts VS Code with the extension against a fixture model
```

Open this folder in VS Code and press F5 to run the extension in a development
host. `npm run test:integration` downloads VS Code unless `VSCODE_EXECUTABLE`
names an installed one. For a package with the server inside, build the server
for the target first: `scripts/build-server.sh linux arm64`, then
`npx vsce package --target linux-arm64`.

## Releasing

The extension has its own version, in `package.json`, apart from the compiler's.

1. Set `version` in `editors/vscode/package.json` and commit it.
2. Tag the commit `vscode-vX.Y.Z` (the same version) and push the tag.

The workflow `.github/workflows/vscode-release.yml` then builds a package for
each of the six platforms (macOS, Linux and Windows, on arm64 and x64), each
with the server for its platform inside, checks the tag against `package.json`,
attaches the packages to a GitHub Release, and publishes them to the
Marketplace. The same packaging runs on every pull request that touches the
extension, without releasing.

Publishing to the Marketplace uses
[trusted publishing](https://code.visualstudio.com/api/working-with-extensions/publishing-extension),
so the repository holds no token. The `quality-connected` publisher needs a
Trusted Publishing policy naming the repository owner `quality-connected`, the
repository `sysml-v2-compiler`, the workflow `vscode-release.yml` and the
environment `marketplace`. The packages on the GitHub Release also install with
`code --install-extension <file>.vsix`. Adding required reviewers to the
`marketplace` environment makes each publish wait for approval.

## Licence

EPL-2.0. The syntax highlighting grammars and the language configuration are
from the SysML v2 Pilot Implementation (see `NOTICE` in the repository).
