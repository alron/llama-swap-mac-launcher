package macos

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework Security
#include <stdlib.h>
#include "trust.h"
*/
import "C"

import "unsafe"

// AuthorityTrusted reports whether this Mac trusts the certificate in the
// PEM file at path (TODO item 95): the user or an administrator set it
// trusted.
func AuthorityTrusted(path string) bool {
	cp := cString(path)
	defer C.free(unsafe.Pointer(cp))
	return C.lsl_authority_trusted(cp) == 1
}
