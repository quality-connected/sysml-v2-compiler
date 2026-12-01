# Examples

The model files in this folder appear under **Examples** in the SysML Library
view, read-only, in folder and file-name order. Add a `.sysml` or `.kerml` file
(in a subfolder to group it) and it is listed; nothing else needs changing.
Check a new example has no problems first:

```
go run ./cmd/sysmlc check editors/vscode/examples
```

Opening an example adds its packages to what names resolve against while it is
open, so give an example's top-level package a name a user's model is unlikely
to use (`VehicleExample`, not `Vehicle`).

The OMG SysML v2 release's example models are EPL-2.0, as this project is
(the release's README says so for all its KerML and SysML models), and are
already vendored unmodified in `testdata/upstream`. If any are added here, keep
them unmodified and credit them in the repository's `NOTICE`.
