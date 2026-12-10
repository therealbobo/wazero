package platform

import (
	"cmp"
	"fmt"
	"slices"
	"unsafe"
)

// codePool suballocates one mapping. Each segment owns whole pages so changes
// to its permissions cannot affect adjacent live code. The caller serializes access.
type codePool struct {
	memory   []byte
	pageSize int
	free     []pageRange // sorted by start, with adjacent ranges coalesced
	live     map[uintptr]codeAllocation
}

type pageRange struct{ start, end int }

type codeAllocation struct {
	startPage int
	size      int
}

func newCodePool(memory []byte, pageSize int) *codePool {
	return &codePool{
		memory:   memory,
		pageSize: pageSize,
		free:     []pageRange{{0, len(memory) / pageSize}},
		live:     make(map[uintptr]codeAllocation),
	}
}

func (p *codePool) allocate(size int) ([]byte, error) {
	if size > 0 && size <= len(p.memory) {
		pages := 1 + (size-1)/p.pageSize
		for i, r := range p.free {
			if r.end-r.start < pages {
				continue
			}
			p.free[i].start += pages
			if p.free[i].start == r.end {
				p.free = slices.Delete(p.free, i, i+1)
			}
			start := r.start * p.pageSize
			b := p.memory[start : start+size : start+size]
			p.live[uintptr(unsafe.Pointer(&b[0]))] = codeAllocation{startPage: r.start, size: size}
			return b, nil
		}
	}
	return nil, fmt.Errorf("JIT code pool cannot allocate %d bytes (capacity %d)", size, len(p.memory))
}

func (p *codePool) pageSlice(b []byte) ([]byte, bool) {
	if len(b) == 0 {
		return nil, false
	}
	alloc, ok := p.live[uintptr(unsafe.Pointer(&b[0]))]
	if !ok || alloc.size != len(b) {
		return nil, false
	}
	start := alloc.startPage * p.pageSize
	pages := 1 + (alloc.size-1)/p.pageSize
	end := start + pages*p.pageSize
	return p.memory[start:end:end], true
}

func (p *codePool) release(b []byte) error {
	if len(b) == 0 {
		return fmt.Errorf("invalid JIT code segment")
	}
	key := uintptr(unsafe.Pointer(&b[0]))
	alloc, ok := p.live[key]
	if !ok || alloc.size != len(b) {
		return fmt.Errorf("invalid JIT code segment")
	}
	start := alloc.startPage
	delete(p.live, key)
	r := pageRange{start, start + 1 + (len(b)-1)/p.pageSize}
	i, _ := slices.BinarySearchFunc(p.free, start, func(a pageRange, b int) int {
		return cmp.Compare(a.start, b)
	})
	mergeLeft := i > 0 && p.free[i-1].end == start
	mergeRight := i < len(p.free) && p.free[i].start == r.end
	switch {
	case mergeLeft && mergeRight:
		p.free[i-1].end = p.free[i].end
		p.free = slices.Delete(p.free, i, i+1)
	case mergeLeft:
		p.free[i-1].end = r.end
	case mergeRight:
		p.free[i].start = start
	default:
		p.free = slices.Insert(p.free, i, r)
	}
	return nil
}
