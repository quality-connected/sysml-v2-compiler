# Developing the VS Code extension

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
