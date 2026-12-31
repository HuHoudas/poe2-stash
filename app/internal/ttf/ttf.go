// Package ttf contient les polices Go (licence dans README des polices).
package ttf

import _ "embed"

//go:embed Go-Medium.ttf
var Medium []byte

//go:embed Go-Bold.ttf
var Bold []byte
