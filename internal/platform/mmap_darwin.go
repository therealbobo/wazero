//go:build !ios

package platform

import (
	"os"
	"runtime"
	"sync"

	"golang.org/x/sys/unix"
)

// Hardened processes with allow-jit may only create one MAP_JIT region.
// Reserve virtual address space once, including across capability probes and
// independent engines. Pages are backed as they are used.
const jitRegionSize = 2 << 30

var (
	jitMu   sync.Mutex
	jitPool *codePool
)

func allocCodeSegment(size int) (b, pages []byte, err error) {
	jitMu.Lock()
	defer jitMu.Unlock()
	if jitPool == nil {
		mem, err := unix.Mmap(-1, 0, jitRegionSize, unix.PROT_READ|unix.PROT_WRITE|unix.PROT_EXEC,
			unix.MAP_ANON|unix.MAP_PRIVATE|unix.MAP_JIT)
		if err != nil {
			return nil, nil, err
		}
		if runtime.GOARCH != "arm64" {
			if err = unix.Mprotect(mem, unix.PROT_NONE); err != nil {
				_ = unix.Munmap(mem)
				return nil, nil, err
			}
		}
		jitPool = newCodePool(mem, os.Getpagesize())
	}

	b, err = jitPool.allocate(size)
	if err != nil {
		return nil, nil, err
	}
	pages, _ = jitPool.pageSlice(b)
	return b, pages, nil
}

func mmapCodeSegment(size int) ([]byte, error) {
	b, pages, err := allocCodeSegment(size)
	if err != nil {
		return nil, err
	}
	if runtime.GOARCH != "arm64" {
		if err = unix.Mprotect(pages, unix.PROT_READ|unix.PROT_WRITE); err != nil {
			jitMu.Lock()
			_ = jitPool.release(b)
			jitMu.Unlock()
			return nil, err
		}
		_ = unix.Madvise(pages, unix.MADV_FREE_REUSE)
		// Recycled pages may retain previous bytes until reclaimed.
		clear(b)
	} else {
		_ = unix.Madvise(pages, unix.MADV_FREE_REUSE)
	}
	return b, nil
}

func munmapCodeSegment(b []byte) error {
	jitMu.Lock()
	defer jitMu.Unlock()
	if jitPool == nil {
		return unix.EINVAL
	}
	pages, ok := jitPool.pageSlice(b)
	if !ok {
		return unix.EINVAL
	}
	if runtime.GOARCH != "arm64" {
		// XNU requires VM_PROT_WRITE for MADV_FREE_REUSABLE to release pages.
		if err := unix.Mprotect(pages, unix.PROT_READ|unix.PROT_WRITE); err != nil {
			return err
		}
		_ = unix.Madvise(pages, unix.MADV_FREE_REUSABLE)
		if err := unix.Mprotect(pages, unix.PROT_NONE); err != nil {
			return err
		}
	} else {
		// Allow the kernel to reclaim physical pages and update footprint accounting.
		_ = unix.Madvise(pages, unix.MADV_FREE_REUSABLE)
	}
	return jitPool.release(b)
}
