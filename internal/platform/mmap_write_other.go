//go:build !(darwin && arm64) || ios

package platform

func writeCodeSegment(code []byte, write func(dst []byte) error) error {
	return write(code)
}
