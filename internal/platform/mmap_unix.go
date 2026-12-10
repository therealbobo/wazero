//go:build unix && (!(darwin && arm64) || ios)

package platform

import "golang.org/x/sys/unix"

// mprotectCodeSegment is like unix.Mprotect with RX permission.
func mprotectCodeSegment(b []byte) (err error) {
	return unix.Mprotect(b, unix.PROT_READ|unix.PROT_EXEC)
}
