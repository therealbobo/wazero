package platform

// WriteCodeSegment runs write, which fills code, a segment from
// MmapCodeSegment not yet passed to MprotectCodeSegment. Every write into a
// code segment must happen inside write, on the calling goroutine (not one it
// starts): on darwin/arm64 the segment is writable only by the calling thread,
// and only for the duration of write. Afterwards the instruction cache is made
// coherent with the writes where the platform needs it.
func WriteCodeSegment(code []byte, write func() error) error {
	return writeCodeSegment(code, write)
}
