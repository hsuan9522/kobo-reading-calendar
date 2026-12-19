package main

/*
#cgo CFLAGS: -Iinclude
#include "fbink_wrapper.h"
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"runtime"
	"unsafe"
)

type fbinkLibrary struct {
	session *C.krc_fbink_session
}

type fbinkDump struct{}

func loadFBInk(path string) (*fbinkLibrary, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	session := C.krc_fbink_open(cPath)
	if session == nil {
		return nil, fmt.Errorf("load FBInk library %q", path)
	}
	runtime.KeepAlive(session)
	return &fbinkLibrary{session: session}, nil
}

func (l *fbinkLibrary) openFramebuffer() (int32, error) {
	return 0, nil
}

func (l *fbinkLibrary) getScreenSize() (int, int, error) {
	var width, height C.uint
	if rv := C.krc_fbink_get_screen_size(l.session, &width, &height); rv != 0 {
		return 0, 0, fmt.Errorf("get FBInk screen size failed")
	}
	runtime.KeepAlive(l.session)
	return int(width), int(height), nil
}

func (l *fbinkLibrary) dumpScreen(fbfd int32) (*fbinkDump, error) {
	if rv := C.krc_fbink_dump(l.session); rv != 0 {
		return nil, fmt.Errorf("fbink_dump failed: %d", rv)
	}
	runtime.KeepAlive(l.session)
	return &fbinkDump{}, nil
}

func (l *fbinkLibrary) restoreScreen(fbfd int32, dump *fbinkDump) error {
	if rv := C.krc_fbink_restore(l.session); rv != 0 {
		return fmt.Errorf("fbink_restore failed: %d", rv)
	}
	C.krc_fbink_wait(l.session)
	runtime.KeepAlive(dump)
	return nil
}

func (l *fbinkLibrary) freeDump(dump *fbinkDump) {
	if dump != nil {
		C.krc_fbink_free_dump(l.session)
	}
}

func (l *fbinkLibrary) drawImage(fbfd int32, path string) error {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	if rv := C.krc_fbink_print_image(l.session, cPath); rv < 0 {
		return fmt.Errorf("fbink_print_image failed: %d", rv)
	}
	C.krc_fbink_wait(l.session)
	return nil
}

func (l *fbinkLibrary) drawImageFull(fbfd int32, path string) error {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	if rv := C.krc_fbink_print_image_full(l.session, cPath); rv < 0 {
		return fmt.Errorf("fbink_print_image_full failed: %d", rv)
	}
	C.krc_fbink_wait(l.session)
	return nil
}

func (l *fbinkLibrary) close(fbfd int32) {
	C.krc_fbink_close(l.session)
}

func (l *fbinkLibrary) watchMark(r rect) error {
	if rv := C.krc_fbink_watch_mark(l.session, C.int(r.x0), C.int(r.y0), C.int(r.w()), C.int(r.h())); rv != 0 {
		return fmt.Errorf("FBInk region capture failed: %d", rv)
	}
	return nil
}

func (l *fbinkLibrary) watchChanged() (bool, error) {
	rv := C.krc_fbink_watch_changed(l.session)
	if rv < 0 {
		return false, fmt.Errorf("FBInk region comparison unavailable")
	}
	return rv != 0, nil
}

func (l *fbinkLibrary) watchClear() { C.krc_fbink_watch_clear(l.session) }
