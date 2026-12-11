package main

import (
	"slices"
	"strings"
	"testing"
)

func TestLlamaServerFlags(t *testing.T) {
	cfg := Config{ServerSocket: "/run/x/llama.sock", Context: 16384, Slots: 6, Members: 3, Cache: "q8_0", GPULayers: 99, Lock: true}
	args := llamaArgs(cfg, "/m/gemma.gguf", "", "")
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
	args = llamaArgs(cfg, "/m/gemma.gguf", "/m/mmproj.gguf", "")
	if slices.Contains(args, "mmap+mlock") || !slices.Contains(args, "f16") || !slices.Contains(args, "--no-mmproj-offload") {
		t.Errorf("without locking, f16, with vision: %v", args)
	}
	if slices.Contains(args, "--spec-type") {
		t.Errorf("a drafter with none given: %v", args)
	}
}

func TestTheDrafterGuessesAhead(t *testing.T) {
	cfg := Config{ServerSocket: "/run/x/llama.sock", Context: 16384, Slots: 6, Members: 3, Cache: "q8_0", GPULayers: 99, Draft: 1}
	line := " " + strings.Join(llamaArgs(cfg, "/m/gemma.gguf", "", "/m/drafter-gemma.gguf"), " ") + " "
	for _, want := range []string{
		" --spec-type draft-mtp ", " --spec-draft-model /m/drafter-gemma.gguf ", " --spec-draft-n-max 1 ",
		" --spec-draft-ngl 99 ", " --cache-type-k-draft q8_0 ", " --cache-type-v-draft q8_0 ",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("missing%s in%s", want, line)
		}
	}
}
