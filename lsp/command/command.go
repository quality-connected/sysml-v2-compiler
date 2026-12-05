// SPDX-License-Identifier: EPL-2.0

// Package command runs the language server as sysml-lsp does, with a program's
// own extension: the way to build a server that does more than sysml-lsp.
//
//	func main() {
//		os.Exit(command.Run("my-lsp", os.Args[1:], os.Stdin, os.Stdout, os.Stderr, extension))
//	}
package command

import (
	"io"

	"github.com/quality-connected/sysml-v2-compiler/internal/lspcmd"
	"github.com/quality-connected/sysml-v2-compiler/lsp"
)

// Run is sysml-lsp with an extension: it takes the same flags, reads the same
// files and returns the same exit status. extension may be nil.
func Run(name string, args []string, in io.Reader, stdout, stderr io.Writer, extension *lsp.Extension) int {
	return lspcmd.Run(name, args, in, stdout, stderr, func(o *lsp.Options) { o.Extension = extension })
}
