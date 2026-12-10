//go:build !ios

package platform

import (
	"runtime"
	"unsafe"
)

// mprotectCodeSegment is a no-op on darwin/arm64: MAP_JIT pages stay mapped
// RWX because XNU rejects mprotect on them, and hardware APRR/SPRR enforces
// W^X per thread via pthread_jit_write_protect_np in writeCodeSegment.
func mprotectCodeSegment(b []byte) error {
	return nil
}

// writeCodeSegment lifts the calling thread's write protection of MAP_JIT
// memory (pthread_jit_write_protect_np(0)) for the duration of write, on a
// thread locked to the goroutine so that the writes happen on the thread the
// protection was lifted for, then restores it and invalidates the instruction
// cache over code (sys_icache_invalidate), as Apple requires before executing
// code written through MAP_JIT. Other threads keep the segment read-execute
// throughout.
func writeCodeSegment(code []byte, write func(dst []byte) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	jitWriteProtect(false)
	defer func() {
		jitWriteProtect(true)
		if len(code) > 0 {
			icacheInvalidate(unsafe.Pointer(&code[0]), len(code))
		}
	}()
	// Recycled pages may retain previous bytes until reclaimed.
	clear(code)
	return write(code)
}

// Implemented in the runtime package (runtime/sys_darwin.go), as
// golang.org/x/sys/unix calls libSystem: no cgo.
//
//go:linkname syscall_syscall syscall.syscall
func syscall_syscall(fn, a1, a2, a3 uintptr) (r1, r2, err uintptr)

func jitWriteProtect(enabled bool) {
	var v uintptr
	if enabled {
		v = 1
	}
	syscall_syscall(libc_pthread_jit_write_protect_np_trampoline_addr, v, 0, 0)
}

func icacheInvalidate(start unsafe.Pointer, n int) {
	syscall_syscall(libc_sys_icache_invalidate_trampoline_addr, uintptr(start), uintptr(n), 0)
}

var (
	libc_pthread_jit_write_protect_np_trampoline_addr uintptr
	libc_sys_icache_invalidate_trampoline_addr        uintptr
)

//go:cgo_import_dynamic libc_pthread_jit_write_protect_np pthread_jit_write_protect_np "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_sys_icache_invalidate sys_icache_invalidate "/usr/lib/libSystem.B.dylib"
