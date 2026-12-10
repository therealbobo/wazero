//go:build !ios

package wazero

import (
	"fmt"
	"os"
	goruntime "runtime"
	"sync"
	"testing"

	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/internal/platform"
	"github.com/tetratelabs/wazero/internal/testing/require"
)

// Also run in CI after signing the test binary with the hardened runtime and
// the allow-jit entitlement. Use independent engines and concurrent compilers
// to exercise the single MAP_JIT region limit and per-thread write protection.
func TestDarwinSharedJITRegion(t *testing.T) {
	require.True(t, platform.CompilerSupported())
	ctx := t.Context()
	instantiate := func() (Runtime, api.Function, error) {
		r := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler())
		mod, err := r.Instantiate(ctx, facWasm)
		if err != nil {
			_ = r.Close(ctx)
			return nil, nil, err
		}
		return r, mod.ExportedFunction("fac-ssa"), nil
	}
	call := func(f api.Function) error {
		result, err := f.Call(ctx, 5)
		if err != nil {
			return err
		}
		if len(result) != 1 || result[0] != 120 {
			return fmt.Errorf("unexpected result %v, want [120]", result)
		}
		return nil
	}

	survivor, f, err := instantiate()
	require.NoError(t, err)
	defer func() { require.NoError(t, survivor.Close(ctx)) }()

	const workers = 4
	errs := make(chan error, workers+1)
	var wg sync.WaitGroup
	wg.Add(workers + 1)
	for range workers {
		go func() {
			defer wg.Done()
			for range 4 {
				other, g, err := instantiate()
				if err != nil {
					errs <- err
					return
				}
				if err := call(g); err != nil {
					_ = other.Close(ctx)
					errs <- err
					return
				}
				if err := other.Close(ctx); err != nil {
					errs <- err
					return
				}
				goruntime.GC() // Let finalizers return unreachable segments to the pool.
			}
		}()
	}
	go func() {
		defer wg.Done()
		for range 32 {
			if err := call(f); err != nil {
				errs <- err
				return
			}
		}
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	goruntime.GC()
	require.NoError(t, call(f))
}

// Run in CI after signing the test binary with the hardened runtime and without
// the allow-jit entitlement. Verifies that NewRuntime falls back to the
// interpreter rather than the process being SIGKILLed.
func TestDarwinHardenedWithoutJIT(t *testing.T) {
	if os.Getenv("WAZERO_TEST_HARDENED_NO_JIT") == "" {
		t.Skip("set WAZERO_TEST_HARDENED_NO_JIT=1 in a hardened binary without allow-jit")
	}
	require.False(t, platform.CompilerSupported())
	ctx := t.Context()
	r := NewRuntime(ctx)
	defer func() { require.NoError(t, r.Close(ctx)) }()
	mod, err := r.Instantiate(ctx, facWasm)
	require.NoError(t, err)
	result, err := mod.ExportedFunction("fac-ssa").Call(ctx, 5)
	require.NoError(t, err)
	require.Equal(t, []uint64{120}, result)
}
