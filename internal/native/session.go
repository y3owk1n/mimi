package native

/*
#include <stdlib.h>
#include "session.h"
*/
import "C"

import "unsafe"

// LoginSession names the login session, or is "" outside one. Window and space
// numbers hold for one session.
func LoginSession() string {
	uuid := C.MimiCopyLoginSession()
	defer C.free(unsafe.Pointer(uuid)) //nolint:nlreturn

	return C.GoString(uuid)
}
