//go:build !ios

package platform

import (
	"errors"
	"os"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/tetratelabs/wazero/internal/testing/require"
)

func TestDarwinPoolExhaustionTriggersGC(t *testing.T) {
	if !CompilerSupported() {
		t.Skip()
	}

	pageSize := os.Getpagesize()
	backing, err := MapCodeSegment(4*pageSize, func([]byte) error { return nil })
	require.NoError(t, err)
	defer func() { require.NoError(t, MunmapCodeSegment(backing)) }()

	jitMu.Lock()
	origPool := jitPool
	jitPool = newCodePool(backing, pageSize)
	jitMu.Unlock()
	defer func() {
		jitMu.Lock()
		jitPool = origPool
		jitMu.Unlock()
	}()

	// Allocate a segment that occupies 3 of the 4 pages and make it unreachable
	// with a finalizer, mirroring wazevo's executablesFinalizer.
	func() {
		type holder struct{ seg []byte }
		h := &holder{}
		var allocErr error
		h.seg, allocErr = MapCodeSegment(3*pageSize, func(dst []byte) error {
			dst[0] = 0xab
			return nil
		})
		require.NoError(t, allocErr)
		runtime.SetFinalizer(h, func(h *holder) {
			if err := MunmapCodeSegment(h.seg); err != nil {
				panic(err)
			}
		})
	}()

	// Without calling runtime.GC() explicitly, allocating another 3-page segment
	// must reclaim the unreachable one via GC and succeed.
	reused, err := MapCodeSegment(3*pageSize, func(dst []byte) error {
		dst[0] = 0xcd
		return nil
	})
	require.NoError(t, err)
	defer func() { require.NoError(t, MunmapCodeSegment(reused)) }()
	require.Equal(t, byte(0xcd), reused[0])

	// While reused is still live, another 3-page allocation cannot fit and must error.
	_, err = MapCodeSegment(3*pageSize, func([]byte) error { return nil })
	require.Error(t, err)
	runtime.KeepAlive(reused)
}

func TestDarwinMunmapInvalidSegmentError(t *testing.T) {
	if !CompilerSupported() {
		t.Skip()
	}

	err := MunmapCodeSegment([]byte{1, 2, 3})
	require.Error(t, err)
	require.True(t, errors.Is(err, unix.EINVAL))
	require.Contains(t, err.Error(), "invalid JIT code segment")
}
