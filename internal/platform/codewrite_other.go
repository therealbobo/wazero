//go:build !(darwin && arm64)

package platform

// writeCodeSegment: the segment is plain read-write memory until
// MprotectCodeSegment, and that mprotect keeps the instruction cache coherent.
// (darwin/amd64 maps MAP_JIT read-write-execute: no per-thread toggle there.)
func writeCodeSegment(_ []byte, write func() error) error {
	return write()
}
