//go:build cgo && (ios || darwin || windows || linux)

// The host owns the one view controller for the lifetime of the process.
// Strings passed to the host are borrowed for the duration of the callback.
package main

/*
#include <stdlib.h>
typedef void (*SNEmitter)(const char *message);
static inline void emitString(SNEmitter fn, const char *text) { fn(text); }
*/
import "C"

import (
	"sync"
	"unsafe"

	"synko.local/iphone/link"
)

var (
	start sync.Mutex
	core  *link.Engine
)

//export SynkoOpen
func SynkoOpen(root, documents *C.char, secret unsafe.Pointer, emit C.SNEmitter) C.int {
	start.Lock()
	defer start.Unlock()
	if root == nil || documents == nil || secret == nil || emit == nil || core != nil {
		return 0
	}
	key := C.GoBytes(secret, 32)
	defer clear(key)
	engine, err := link.New(C.GoString(root), C.GoString(documents), key, func(message string) {
		p := C.CString(message)
		C.emitString(emit, p)
		C.free(unsafe.Pointer(p))
	})
	if err != nil {
		return 0
	}
	core = engine
	return 1
}

//export SynkoNetwork
func SynkoNetwork(active C.int, networks *C.char) {
	if core != nil {
		core.SetNetwork(active != 0, C.GoString(networks))
	}
}

//export SynkoPost
func SynkoPost(message *C.char) {
	if core != nil {
		core.Post(C.GoString(message))
	}
}

//export SynkoImport
func SynkoImport(sid, path, name *C.char, directory C.int) C.int {
	if core != nil && core.Import(C.GoString(sid), C.GoString(path), C.GoString(name), directory != 0) {
		return 1
	}
	return 0
}

//export SynkoLocation
func SynkoLocation(id *C.char) *C.char {
	if core == nil {
		return nil
	}
	if p := core.Location(C.GoString(id)); p != "" {
		return C.CString(p)
	}
	return nil
}

func main() {}
