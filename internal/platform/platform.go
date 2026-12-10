// Package platform includes runtime-specific code needed for the compiler or otherwise.
package platform

import (
	"runtime"

	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// CompilerSupported includes constraints here and also the assembler.
func CompilerSupported() bool {
	return CompilerSupports(api.CoreFeaturesV2)
}

func CompilerSupports(features api.CoreFeatures) bool {
	if !compilerPlatformSupports(features) {
		return false
	}
	// Won't panic
	return executableMmapSupported()
}

func compilerPlatformSupports(features api.CoreFeatures) bool {
	switch runtime.GOOS {
	case "linux", "darwin", "freebsd", "netbsd", "windows":
		if runtime.GOARCH == "arm64" {
			if features.IsEnabled(experimental.CoreFeaturesThreads) {
				return CpuFeatures.Has(CpuFeatureArm64Atomic)
			}
			return true
		}
		fallthrough
	case "dragonfly", "solaris", "illumos":
		return runtime.GOARCH == "amd64" && CpuFeatures.Has(CpuFeatureAmd64SSE4_1)
	default:
		return false
	}
}

// MapCodeSegment allocates an executable code segment of size bytes, invokes
// write to populate it, and transitions the segment to read-execute.
// On failure or panic, the segment is unmapped before returning.
//
// Every write to the code segment must happen inside write on the calling
// goroutine, and write must not call MapCodeSegment: on darwin/arm64 the
// segment is writable only on the calling thread for the duration of write,
// and the instruction cache is invalidated afterwards.
func MapCodeSegment(size int, write func(dst []byte) error) ([]byte, error) {
	if size == 0 {
		panic("BUG: MapCodeSegment with zero length")
	}
	seg, err := mmapCodeSegment(size)
	if err != nil {
		return nil, err
	}
	var ok bool
	defer func() {
		if !ok {
			_ = MunmapCodeSegment(seg)
		}
	}()
	if err = writeCodeSegment(seg, write); err != nil {
		return nil, err
	}
	if err = mprotectCodeSegment(seg); err != nil {
		return nil, err
	}
	ok = true
	return seg, nil
}

// MunmapCodeSegment unmaps the given memory region.
func MunmapCodeSegment(code []byte) error {
	if len(code) == 0 {
		panic("BUG: MunmapCodeSegment with zero length")
	}
	return munmapCodeSegment(code)
}

func executableMmapSupported() bool {
	seg, err := mmapCodeSegment(1)
	if err != nil {
		return false
	}
	defer func() {
		_ = MunmapCodeSegment(seg)
	}()
	if err := mprotectCodeSegment(seg); err != nil {
		return false
	}
	return true
}
