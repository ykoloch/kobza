// Package tutor holds the tutorial text: a file to learn the editor in,
// opened in a buffer of its own by kobza --tutor and :tutor.
package tutor

import _ "embed"

//go:embed tutor.txt
var text []byte

// Text is the tutorial. The caller gets its own copy: the buffer built
// on it must not be able to change the original.
func Text() []byte { return append([]byte(nil), text...) }
