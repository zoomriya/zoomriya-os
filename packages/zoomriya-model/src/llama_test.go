package main

import (
	"slices"
	"strings"
	"testing"
)

func TestLlamaServerFlags(t *testing.T) {
	cfg := Config{ServerSocket: "/run/x/llama.sock", Context: 16384, Slots: 6, Members: 3, Cache: "q8_0", GPULayers: 99, Lock: true}
	args := llamaArgs(cfg, "/m/gemma.gguf", "")
	line := " " + strings.Join(args, " ") + " "
	for _, want := range []string{
		" --parallel 6 ", " --kv-unified ", " --ctx-size 16384 ", " --swa-full ",
		" --cache-type-k q8_0 ", " --cache-type-v q8_0 ", " --flash-attn on ",
		" --reasoning off ", " --no-webui ", " --cache-ram 0 ", " --offline ", " --load-mode mmap+mlock ", " --no-mmproj ",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("missing%s in%s", want, line)
		}
	}
	cfg.Lock, cfg.Cache = false, "f16"
	args = llamaArgs(cfg, "/m/gemma.gguf", "/m/mmproj.gguf")
	if slices.Contains(args, "mmap+mlock") || !slices.Contains(args, "f16") || !slices.Contains(args, "--no-mmproj-offload") {
		t.Errorf("without locking, f16, with vision: %v", args)
	}
}
