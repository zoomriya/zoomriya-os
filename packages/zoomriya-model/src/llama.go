// Starting llama.cpp's llama-server with one model, on a socket only this
// service can open (its own runtime folder, mode 0700), behind a key made at
// each start and known only to this service (passed in its environment,
// which other accounts can't read, not on its command line). No TCP port.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"zoomriya.com/os/localhttp"
)

// LoadTimeout: how long a model may take to load (E4B on a slow disk).
const LoadTimeout = 10 * time.Minute

func startLlamaServer(cfg Config) Starter {
	return func(model, vision string) (*Running, error) {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		// A socket left by a llama-server that was killed would stop it binding.
		_ = os.Remove(cfg.ServerSocket)
		base, client, err := localhttp.Client("unix:"+cfg.ServerSocket, 0)
		if err != nil {
			return nil, err
		}
		drafter := ""
		if cfg.Draft > 0 {
			drafter = DrafterFor(model)
		}
		args := llamaArgs(cfg, model, vision, drafter)
		cmd := exec.Command(cfg.Server, args...)
		cmd.Env = append(os.Environ(), "LLAMA_API_KEY="+hex.EncodeToString(key))
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		// It goes when this service goes, however that happens.
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		done := make(chan struct{})
		var exit error
		go func() {
			exit = cmd.Wait()
			close(done)
		}()
		stop := func() {
			_ = cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(15 * time.Second):
				_ = cmd.Process.Kill()
				<-done
			}
		}
		running := &Running{
			Base:   base,
			Client: client,
			Key:    hex.EncodeToString(key),
			Sees:   vision != "",
			PID:    cmd.Process.Pid,
			Done:   done,
			Stop:   stop,
		}
		if err := waitHealthy(running.Base, localhttp.Transport(cfg.ServerSocket), done, LoadTimeout); err != nil {
			stop()
			if exit != nil {
				return nil, fmt.Errorf("%w (%v)", err, exit)
			}
			return nil, err
		}
		return running, nil
	}
}

// waitHealthy waits until llama-server says the model is loaded.
func waitHealthy(base string, transport http.RoundTripper, done <-chan struct{}, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	client := &http.Client{Timeout: 2 * time.Second, Transport: transport}
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return errors.New("llama-server stopped while loading the model")
		case <-ctx.Done():
			return errors.New("the model took too long to load")
		case <-tick.C:
			response, err := client.Get(base + "/health")
			if err == nil {
				response.Body.Close()
				if response.StatusCode == http.StatusOK {
					return nil
				}
			}
		}
	}
}

// llamaArgs: llama-server's command line for a model, its vision file and
// its drafter ("" for none).
func llamaArgs(cfg Config, model, vision, drafter string) []string {
	// Half the cores: the box has other work, and llama.cpp gains little
	// from hyper-threads.
	threads := strconv.Itoa(max(1, runtime.NumCPU()/2))
	args := []string{
		"--model", model,
		// A host ending in .sock: llama-server listens on that socket.
		"--host", cfg.ServerSocket,
		"--ctx-size", strconv.Itoa(cfg.Context),
		// On the graphics chip when the box has one (build: Vulkan).
		"--n-gpu-layers", strconv.Itoa(cfg.GPULayers),
		"--threads", threads, "--threads-batch", threads,
		"--batch-size", "1024",
		// Several answers at once (cfg.Slots; the front decides whose),
		// written in one batch, all sharing the one context
		// (--kv-unified): each request keeps its own prompt's beginning,
		// so Myira's tool choice and her answer, and each member's next
		// question, reuse what was read (about 1.4 s of reading instead of
		// 5 s) and one never wipes another's. A long prompt can still use
		// the whole context when the others are short.
		"--parallel", strconv.Itoa(cfg.Slots),
		"--kv-unified",
		// The cache at q8_0 takes half the memory of f16, so the larger
		// shared context costs what 8192 tokens did; quantized caches
		// need flash attention.
		"--cache-type-k", cfg.Cache, "--cache-type-v", cfg.Cache,
		"--flash-attn", "on",
		// Gemma's sliding-window layers kept whole (about 0.25 GB more),
		// so a new question can reuse the model's reading of the rules
		// every prompt begins with (Myira puts them first): about 0.7 s
		// to read instead of 6 s on the box's CPU. Without it llama.cpp
		// can't rewind those layers and reads every prompt from the top.
		"--swa-full",
		// The model's own chat template (Gemma 4's), as the apps had.
		"--jinja",
		// An answer, never the model's thinking.
		"--reasoning", "off",
		// Nothing kept or shown: no web page, no slots (they hold the
		// prompts), no prompt cache beyond the one answer's own.
		"--no-webui", "--no-slots", "--cache-ram", "0",
		"--offline",
		"--log-verbosity", "1",
	}
	// On the graphics chip, the model's layers live in the chip's memory:
	// the file is mapped but not locked, so the box can drop what it read
	// (1.45 GB for the whole service on the M6, 15 December 2026, against
	// 5.7 GB with 2.3 GB locked; with no swap that left the box too little).
	// Mapped answers sooner than read in (--load-mode none: 6 at once,
	// the slowest first words 3.3 s against 4.4 s).
	// On the CPU, the model kept in memory (W-3): never swapped out, so
	// the first answer after a quiet hour is as quick as the rest. Its
	// unit allows it (LimitMEMLOCK=infinity); without that, llama.cpp
	// only warns and goes on.
	// (This llama.cpp names it --load-mode mmap+mlock; there is no --mlock.)
	if cfg.Chip {
		args = append(args, "--load-mode", "mmap")
	} else if cfg.Lock {
		args = append(args, "--load-mode", "mmap+mlock")
	}
	// The model's own drafter (S-1) guesses cfg.Draft words ahead and the
	// model checks them in one step: the same answer, sooner when most
	// guesses are kept. Its cache on the same chip and of the same type.
	if drafter != "" {
		args = append(args,
			"--spec-type", "draft-mtp", "--spec-draft-model", drafter,
			"--spec-draft-n-max", strconv.Itoa(cfg.Draft),
			"--spec-draft-ngl", strconv.Itoa(cfg.GPULayers),
			"--cache-type-k-draft", cfg.Cache, "--cache-type-v-draft", cfg.Cache)
	}
	if vision != "" {
		args = append(args, "--mmproj", vision, "--no-mmproj-offload")
	} else {
		args = append(args, "--no-mmproj")
	}
	return args
}
