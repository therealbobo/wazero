package platform

import "golang.org/x/sys/unix"

// mmapCodeSegment maps the code with MAP_JIT: the only executable anonymous
// memory a hardened-runtime process may map, and only with the
// com.apple.security.cs.allow-jit entitlement (without it, the mmap fails,
// CompilerSupported reports false and wazero falls back to the interpreter,
// instead of the process being SIGKILLed the first time it runs the code).
//
// On arm64, a MAP_JIT page is writable or executable per thread, never both:
// see WriteCodeSegment, which every write into the segment goes through.
// MprotectCodeSegment then drops write for good, for every thread.
func mmapCodeSegment(size int) ([]byte, error) {
	return unix.Mmap(
		-1,
		0,
		size,
		unix.PROT_READ|unix.PROT_WRITE|unix.PROT_EXEC,
		unix.MAP_ANON|unix.MAP_PRIVATE|unix.MAP_JIT,
	)
}
