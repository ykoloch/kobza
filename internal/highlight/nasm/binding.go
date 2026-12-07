// Package nasm is the tree-sitter grammar for NASM assembly, which the
// smacker bindings don't ship. The C source is naclsn/tree-sitter-nasm at
// the revision Helix uses (570f3d7), generated parser unchanged (MIT).
package nasm

//#include "tree_sitter/parser.h"
//TSLanguage *tree_sitter_nasm();
import "C"
import (
	"unsafe"

	sitter "github.com/smacker/go-tree-sitter"
)

// GetLanguage is the NASM grammar.
func GetLanguage() *sitter.Language {
	return sitter.NewLanguage(unsafe.Pointer(C.tree_sitter_nasm()))
}
