package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTheBoxPicksItsOwnSettings(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		memory int64
		chip   bool
		want   Fit
	}{
		{16 * gb, true, Fit{6, 3}},
		{15 * gb, true, Fit{6, 3}}, // 16 GB as the kernel counts it
		{32 * gb, true, Fit{8, 3}},
		{31 * gb, true, Fit{8, 3}},
		{16 * gb, false, Fit{4, 2}},
		{8 * gb, true, Fit{3, 2}},
		{0, true, Fit{6, 3}}, // unknown: the M6's
	} {
		if got := settingsFor(c.memory, c.chip); got != c.want {
			t.Errorf("%d GB, chip %v: %+v, want %+v", c.memory/gb, c.chip, got, c.want)
		}
	}
}

func TestMemoryIsReadFromTheKernel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meminfo")
	os.WriteFile(path, []byte("MemTotal:       16000000 kB\nMemFree:  1 kB\n"), 0o644)
	if got := memoryBytes(path); got != 16000000*1024 {
		t.Errorf("read %d", got)
	}
	if memoryBytes(filepath.Join(t.TempDir(), "none")) != 0 {
		t.Error("no file should read as 0")
	}
}

func TestAWarmUpQuestionAfterLoading(t *testing.T) {
	h := newHarness(t, "gemma-4-E2B-it-Q4_K_M.gguf")
	h.engine.WarmUp = true
	h.load("gemma-4-E2B-it-Q4_K_M.gguf")
	for i := 0; i < 200; i++ {
		h.llama.mu.Lock()
		last := h.llama.last
		h.llama.mu.Unlock()
		if last != nil {
			if last["max_tokens"] != float64(1) {
				t.Errorf("warm-up asked %v", last)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no warm-up question after loading")
}

func TestTheDrafterIsOffUnlessSet(t *testing.T) {
	for value, want := range map[string]int{"": 0, "1": 1, "2": 2, "9": 0, "-1": 0, "x": 0} {
		t.Setenv("ZOOMRIYA_MODEL_DRAFT", value)
		if got := configFromEnv().Draft; got != want {
			t.Errorf("ZOOMRIYA_MODEL_DRAFT=%q: %d, want %d", value, got, want)
		}
	}
}
