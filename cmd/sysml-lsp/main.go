// SPDX-License-Identifier: EPL-2.0

// Command sysml-lsp runs a Language Server Protocol server for SysML v2 and
// KerML on standard input and output, or on a TCP address.
//
//	sysml-lsp [-listen addr] [-library-cache dir] [-virtual-library] [-version]
//
// With -listen each connection gets a server of its own. The standard library's
// files, which go to definition opens, are written to the user's cache
// directory, or to -library-cache; with -virtual-library they are sent as
// sysml-library: URIs instead, for a client that reads them from the server. The server loads every .sysml and .kerml
// file under the folders the editor names, and the editor's unsaved buffers
// take precedence. sysmlc lsp runs the same server.
package main

import (
	"os"

	"github.com/quality-connected/sysml-v2-compiler/internal/lspcmd"
)

func main() { os.Exit(lspcmd.Run("sysml-lsp", os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
