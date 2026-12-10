package platform

import (
	"math"
	"testing"

	"github.com/tetratelabs/wazero/internal/testing/require"
)

func TestCodePool(t *testing.T) {
	const page = 16
	memory := make([]byte, 4*page)
	pool := newCodePool(memory, page)
	alloc := func(size int) []byte {
		t.Helper()
		b, err := pool.allocate(size)
		require.NoError(t, err)
		require.Equal(t, size, len(b))
		require.Equal(t, size, cap(b))
		return b
	}

	first, middle, last := alloc(1), alloc(page+1), alloc(page)
	require.True(t, &first[0] == &memory[0])
	require.True(t, &middle[0] == &memory[page])
	require.True(t, &last[0] == &memory[3*page])

	pages, ok := pool.pageSlice(first)
	require.True(t, ok)
	require.Equal(t, page, len(pages))
	require.True(t, &pages[0] == &memory[0])
	pages, ok = pool.pageSlice(middle)
	require.True(t, ok)
	require.Equal(t, 2*page, len(pages))
	require.True(t, &pages[0] == &memory[page])
	_, ok = pool.pageSlice(nil)
	require.False(t, ok)
	_, ok = pool.pageSlice(middle[:1])
	require.False(t, ok)

	for _, size := range []int{-1, 0, 1, math.MaxInt} {
		_, err := pool.allocate(size)
		require.Error(t, err)
	}

	require.Error(t, pool.release(middle[:1]))
	require.Error(t, pool.release(middle[1:]))
	require.NoError(t, pool.release(first)) // isolated
	require.Error(t, pool.release(first))
	_, ok = pool.pageSlice(first)
	require.False(t, ok)
	require.NoError(t, pool.release(last)) // isolated at end
	_, err := pool.allocate(2 * page)
	require.Error(t, err)                    // The free pages are separated by a live segment.
	require.NoError(t, pool.release(middle)) // coalesce with both left and right
	whole := alloc(len(memory))
	require.True(t, &whole[0] == &memory[0])
	require.NoError(t, pool.release(whole))

	// Exercise left-only and right-only coalescing.
	p0, p1, p2, p3 := alloc(1), alloc(1), alloc(1), alloc(1)
	require.NoError(t, pool.release(p1)) // isolated
	require.NoError(t, pool.release(p0)) // merge right
	require.NoError(t, pool.release(p2)) // merge left
	require.NoError(t, pool.release(p3)) // merge left
	require.Equal(t, []pageRange{{0, 4}}, pool.free)
}
