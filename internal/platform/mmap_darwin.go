//go:build !ios

package platform

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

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

func tryAllocCodeSegment(size int) (b, pages []byte, capacity int, err error) {
	jitMu.Lock()
	defer jitMu.Unlock()
	if jitPool == nil {
		mem, err := unix.Mmap(-1, 0, jitRegionSize, unix.PROT_READ|unix.PROT_WRITE|unix.PROT_EXEC,
			unix.MAP_ANON|unix.MAP_PRIVATE|unix.MAP_JIT)
		if err != nil {
			return nil, nil, 0, err
		}
		if runtime.GOARCH != "arm64" {
			if err = unix.Mprotect(mem, unix.PROT_NONE); err != nil {
				_ = unix.Munmap(mem)
				return nil, nil, 0, err
			}
		}
		jitPool = newCodePool(mem, os.Getpagesize())
	}

	b, err = jitPool.allocate(size)
	if err != nil {
		return nil, nil, len(jitPool.memory), err
	}
	pages, _ = jitPool.pageSlice(b)
	return b, pages, len(jitPool.memory), nil
}

func allocCodeSegment(size int) (b, pages []byte, err error) {
	var capacity int
	b, pages, capacity, err = tryAllocCodeSegment(size)
	if err == nil || size <= 0 || size > capacity {
		return b, pages, err
	}
	// Code segments are returned to the pool by GC finalizers, which the Go
	// heap pacer does not track. Run GC without holding jitMu (finalizers
	// acquire it) and wait for queued finalizers to drain before giving up.
	runtime.GC()
	for range 2 {
		if !waitForFinalizers() {
			break
		}
		if b, pages, _, err = tryAllocCodeSegment(size); err == nil {
			return b, pages, nil
		}
	}
	return nil, nil, err
}

// waitForFinalizers schedules a sentinel finalizer and waits briefly for the
// runtime's finalizer goroutine to run it. Two calls after an initial GC
// guarantee that all finalizers enqueued by that GC have completed, even if
// the first sentinel landed in the same finalizer block and ran ahead of them.
func waitForFinalizers() bool {
	done := make(chan struct{})
	func() {
		// Exceed maxTinySize (16 bytes) so the tiny allocator cannot keep the
		// sentinel reachable alongside unrelated objects.
		sentinel := new([32]byte)
		runtime.SetFinalizer(sentinel, func(*[32]byte) { close(done) })
	}()
	runtime.GC()
	timer := time.NewTimer(100 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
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
		return fmt.Errorf("JIT code pool not initialized: %w", unix.EINVAL)
	}
	pages, ok := jitPool.pageSlice(b)
	if !ok {
		return fmt.Errorf("invalid JIT code segment: %w", unix.EINVAL)
	}
	var mprotectErr error
	if runtime.GOARCH != "arm64" {
		// XNU requires VM_PROT_WRITE for MADV_FREE_REUSABLE to release pages.
		if err := unix.Mprotect(pages, unix.PROT_READ|unix.PROT_WRITE); err != nil {
			mprotectErr = err
		} else {
			_ = unix.Madvise(pages, unix.MADV_FREE_REUSABLE)
		}
		if err := unix.Mprotect(pages, unix.PROT_NONE); err != nil && mprotectErr == nil {
			mprotectErr = err
		}
	} else {
		// Allow the kernel to reclaim physical pages and update footprint accounting.
		_ = unix.Madvise(pages, unix.MADV_FREE_REUSABLE)
	}
	if err := jitPool.release(b); err != nil {
		return err
	}
	return mprotectErr
}
