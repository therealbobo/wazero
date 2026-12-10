package platform

import (
	"errors"
	"testing"

	"github.com/tetratelabs/wazero/internal/testing/require"
)

func Test_MapCodeSegment(t *testing.T) {
	if !CompilerSupported() {
		t.Skip()
	}

	code, err := MapCodeSegment(1234, func(dst []byte) error {
		dst[0] = 0xaa
		dst[len(dst)-1] = 0x55
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1234, len(code))
	require.Equal(t, byte(0xaa), code[0])
	require.Equal(t, byte(0x55), code[len(code)-1])
	require.NoError(t, MunmapCodeSegment(code))

	t.Run("recycled pages are zeroed", func(t *testing.T) {
		reused, err := MapCodeSegment(1234, func(dst []byte) error {
			for i, b := range dst {
				if b != 0 {
					t.Fatalf("expected zeroed byte at %d, got %#x", i, b)
				}
			}
			return nil
		})
		require.NoError(t, err)
		require.NoError(t, MunmapCodeSegment(reused))
	})

	t.Run("unmaps on write error", func(t *testing.T) {
		var leaked []byte
		wantErr := errors.New("write failed")
		seg, err := MapCodeSegment(100, func(dst []byte) error {
			leaked = dst
			return wantErr
		})
		require.Nil(t, seg)
		require.Equal(t, wantErr, err)
		require.Error(t, MunmapCodeSegment(leaked))
	})

	t.Run("unmaps on write panic", func(t *testing.T) {
		var leaked []byte
		captured := require.CapturePanic(func() {
			_, _ = MapCodeSegment(100, func(dst []byte) error {
				leaked = dst
				panic("boom")
			})
		})
		require.EqualError(t, captured, "boom")
		require.Error(t, MunmapCodeSegment(leaked))
	})

	t.Run("panic on zero length", func(t *testing.T) {
		captured := require.CapturePanic(func() {
			_, _ = MapCodeSegment(0, func([]byte) error { return nil })
		})
		require.EqualError(t, captured, "BUG: MapCodeSegment with zero length")
	})
}

func Test_MunmapCodeSegment(t *testing.T) {
	if !CompilerSupported() {
		t.Skip()
	}

	// Errors if never mapped
	require.Error(t, MunmapCodeSegment([]byte{1, 2, 3, 5}))

	newCode, err := MapCodeSegment(100, func([]byte) error { return nil })
	require.NoError(t, err)
	// First munmap should succeed.
	require.NoError(t, MunmapCodeSegment(newCode))
	// Double munmap should fail.
	require.Error(t, MunmapCodeSegment(newCode))

	t.Run("panic on zero length", func(t *testing.T) {
		captured := require.CapturePanic(func() {
			_ = MunmapCodeSegment(make([]byte, 0))
		})
		require.EqualError(t, captured, "BUG: MunmapCodeSegment with zero length")
	})
}
