package main

import (
	"errors"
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

func TestTheDrafterGuessesTwoUnlessSet(t *testing.T) {
	for value, want := range map[string]int{"": 2, "0": 0, "1": 1, "2": 2, "9": 2, "-1": 2, "x": 2} {
		t.Setenv("ZOOMRIYA_MODEL_DRAFT", value)
		if got := configFromEnv().Draft; got != want {
			t.Errorf("ZOOMRIYA_MODEL_DRAFT=%q: %d, want %d", value, got, want)
		}
	}
}

func TestTheGraphicsChipsMemoryIsCounted(t *testing.T) {
	drm := t.TempDir()
	// The M6: 6 GB for the Radeon 760M; the connectors are no cards.
	for _, d := range []string{"card0/device", "card0-HDMI-A-1/device", "renderD128"} {
		os.MkdirAll(filepath.Join(drm, d), 0o755)
	}
	os.WriteFile(filepath.Join(drm, "card0/device/mem_info_vram_total"), []byte("6442450944\n"), 0o644)
	os.WriteFile(filepath.Join(drm, "card0-HDMI-A-1/device/mem_info_vram_total"), []byte("6442450944\n"), 0o644)
	if got := graphicsMemory(drm); got != 6442450944 {
		t.Errorf("graphics memory %d", got)
	}
	if graphicsMemory(t.TempDir()) != 0 {
		t.Error("memory found with no chip")
	}
	// What the OS sees of the M6 (9.5 GB) and its chip's 6 GB: a 16 GB box.
	const gb = 1 << 30
	if fit := settingsFor(9980036*1024+6442450944, true); fit.Slots != 6 || fit.Members != 3 {
		t.Errorf("the M6: %+v", fit)
	}
}

func TestTheModelsMemoryLimit(t *testing.T) {
	const gb = int64(1) << 30
	for _, c := range []struct{ total, limit, want int64 }{
		{10 * gb, 8 * gb, 8 * gb}, // the unit's limit, under the box's less 2 GB
		{10 * gb, 9 * gb, 8 * gb}, // the rest of the box keeps 2 GB
		{10 * gb, 0, 8 * gb},      // no limit
		{0, 8 * gb, 8 * gb},       // the box's memory unknown
		{0, 0, 0},                 // nothing known
	} {
		if got := hostMemory(c.total, c.limit); got != c.want {
			t.Errorf("hostMemory(%d, %d) = %d, want %d", c.total, c.limit, got, c.want)
		}
	}
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "system.slice/zoomriya-model.service"), 0o755)
	os.WriteFile(filepath.Join(root, "system.slice/zoomriya-model.service/memory.max"), []byte("8589934592\n"), 0o644)
	self := filepath.Join(t.TempDir(), "cgroup")
	os.WriteFile(self, []byte("0::/system.slice/zoomriya-model.service\n"), 0o644)
	if got := cgroupLimit(self, root); got != 8*gb {
		t.Errorf("cgroup limit %d", got)
	}
	os.WriteFile(filepath.Join(root, "system.slice/zoomriya-model.service/memory.max"), []byte("max\n"), 0o644)
	if got := cgroupLimit(self, root); got != 0 {
		t.Errorf("no limit read as %d", got)
	}
}

func TestAModelTooBigIsRefusedBeforeLoading(t *testing.T) {
	dir := t.TempDir()
	DraftersDir = t.TempDir()
	t.Cleanup(func() { DraftersDir = "/usr/share/zoomriya-model" })
	sized := func(name string, size int64) {
		f, _ := os.Create(filepath.Join(dir, name))
		f.Truncate(size)
		f.Close()
	}
	const gb = int64(1) << 30
	sized("gemma-4-E2B-it-QAT-Q4_0.gguf", 3*gb)
	sized("mmproj-gemma-4-E2B-it-BF16.gguf", gb)
	sized("gemma-4-E4B-it-Q4_K_M.gguf", 5*gb)
	sized("mmproj-gemma-4-E4B-it-BF16.gguf", gb)
	sized("drafter-gemma-4-E4B-it-Q4_K_M.gguf", gb/10)
	for _, c := range []struct {
		name string
		cfg  Config
		file string
		ok   bool
	}{
		{"E2B on the chip", Config{Chip: true, GraphicsMemory: 6 * gb, HostMemory: 4 * gb}, "gemma-4-E2B-it-QAT-Q4_0.gguf", true},
		{"E4B on a larger chip", Config{Chip: true, GraphicsMemory: 8 * gb, HostMemory: 4 * gb, Draft: 2}, "gemma-4-E4B-it-Q4_K_M.gguf", true},
		{"E4B, chip too small", Config{Chip: true, GraphicsMemory: 4 * gb, HostMemory: 6 * gb, Draft: 2}, "gemma-4-E4B-it-Q4_K_M.gguf", false},
		{"E2B on the CPU", Config{HostMemory: 6 * gb}, "gemma-4-E2B-it-QAT-Q4_0.gguf", true},
		{"E4B on the CPU", Config{HostMemory: 6 * gb}, "gemma-4-E4B-it-Q4_K_M.gguf", false},
		{"memory unknown", Config{}, "gemma-4-E4B-it-Q4_K_M.gguf", true},
	} {
		c.cfg.ModelsDir, c.cfg.Slots, c.cfg.Members = dir, 1, 1
		e := NewEngine(c.cfg, func(string, string) (*Running, error) { return nil, errors.New("not in this test") })
		err := e.fits(c.file)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
		if !c.ok {
			if err := e.Choose(c.file); err != errTooBig {
				t.Errorf("%s: chosen: %v", c.name, err)
			}
			if e.SavedChoice() != "" {
				t.Errorf("%s: a model too big was saved as the choice", c.name)
			}
			if err := e.StartLoading(c.file); err != errTooBig {
				t.Errorf("%s: loading: %v", c.name, err)
			}
		}
	}
}

func TestOnTheChipTheModelIsNotKeptTwice(t *testing.T) {
	has := func(args []string, mode string) bool {
		for i, a := range args {
			if a == "--load-mode" && i+1 < len(args) && args[i+1] == mode {
				return true
			}
		}
		return false
	}
	if args := llamaArgs(Config{Lock: true, Chip: true, GPULayers: 99, Slots: 1}, "m.gguf", "", ""); !has(args, "mmap") {
		t.Errorf("on the chip: %v", args)
	}
	if args := llamaArgs(Config{Lock: true, Slots: 1}, "m.gguf", "", ""); !has(args, "mmap+mlock") {
		t.Errorf("on the CPU: %v", args)
	}
}
