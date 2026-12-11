// zoomriya-modeld: the box's model service (box-desktop.md §4, Myira). It
// keeps one language model in memory, in llama.cpp's llama-server, and
// answers everyone who needs it on its socket (/run/zoomriya/model.sock, no
// TCP port): Box Desktop's Myira and, when installed, the ZOOMRIYA apps, with
// the API they already use (/myira/api/v1/complete, /complete/stream,
// /describe, /model).
//
// It has no assistant of its own: no prompts, no tools, no memory. It checks
// who is asking (a ZOOMRIYA ID token), queues the answers by priority, a few
// members at once, lets an admin choose the model, and forgets every question as soon
// as it is answered. Nothing sent here is stored or logged.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"zoomriya.com/os/localhttp"
)

// Config is where everything is: the box's paths by default, the
// environment's elsewhere (development, tests).
type Config struct {
	// Socket: where it answers when systemd passes no socket
	// (zoomriya-model.socket does on the box): development. Never behind the
	// gateway.
	Socket string
	// IDAPI: ZOOMRIYA ID's address (unix:id.sock:/id/api/v1), for its keys.
	IDAPI string
	// ModelsDir: the installed GGUF chat models (and their vision files).
	ModelsDir string
	// DefaultModel: used until an admin chooses one.
	DefaultModel string
	// StateDir: the admin's choice (model.json).
	StateDir string
	// Server: llama.cpp's llama-server; ServerSocket, the socket it listens
	// on, in this service's own runtime folder, behind a key only this
	// service knows.
	Server       string
	ServerSocket string
	// Context: the one context all slots share (--kv-unified), in tokens.
	Context int
	// Slots: answers llama-server writes at once (--parallel); Members: how
	// many of them may be members' (the rest: tool choices, an app's work).
	Slots, Members int
	// Cache: the type of the model's cache (q8_0: half the memory of f16).
	Cache string
	// Lock: keep the model in memory (--mlock).
	Lock bool
	// GPULayers: how many of the model's layers go to the graphics chip
	// (Vulkan): all of them by default; 0 keeps the model on the CPU. With
	// no graphics chip llama.cpp uses the CPU whatever this says.
	GPULayers int
	// Preload: load the chosen model at start, so the first answer is quick.
	Preload bool
	// Draft: words the model's own drafter guesses ahead (MTP, S-1), when
	// one is installed beside the model (DrafterFor); 0: no drafter.
	Draft int
}

func env(name, fallback string) string {
	if v, ok := os.LookupEnv(name); ok && v != "" {
		return v
	}
	return fallback
}

func configFromEnv() Config {
	context, err := strconv.Atoi(env("ZOOMRIYA_MODEL_CONTEXT", "16384"))
	if err != nil || context < 512 {
		context = 16384
	}
	gpu, err := strconv.Atoi(env("ZOOMRIYA_MODEL_GPU_LAYERS", "99"))
	if err != nil || gpu < 0 {
		gpu = 99
	}
	// The box's own settings for its memory and chip (H-5); each one can
	// still be set in the environment.
	fit := settingsFor(memoryBytes("/proc/meminfo"), gpu > 0)
	slots, err := strconv.Atoi(env("ZOOMRIYA_MODEL_SLOTS", strconv.Itoa(fit.Slots)))
	if err != nil || slots < 1 || slots > 16 {
		slots = fit.Slots
	}
	members, err := strconv.Atoi(env("ZOOMRIYA_MODEL_MEMBERS", strconv.Itoa(fit.Members)))
	if err != nil || members < 1 {
		members = fit.Members
	}
	// Off until the M6 shows it faster with 3 people asking (model-faster.md §6.1).
	draft, err := strconv.Atoi(env("ZOOMRIYA_MODEL_DRAFT", "0"))
	if err != nil || draft < 0 || draft > 4 {
		draft = 0
	}
	cache := env("ZOOMRIYA_MODEL_CACHE", "q8_0")
	if cache != "q8_0" && cache != "f16" {
		cache = "q8_0"
	}
	return Config{
		Socket:       env("ZOOMRIYA_MODEL_SOCKET", localhttp.SocketPath("model.sock")),
		IDAPI:        env("ZOOMRIYA_ID_URL", "unix:id.sock:/id/api/v1"),
		ModelsDir:    env("ZOOMRIYA_MODEL_DIR", "/data/models/llms"),
		DefaultModel: env("ZOOMRIYA_MODEL_FILE", "gemma-4-E2B-it-Q4_K_M.gguf"),
		StateDir:     env("ZOOMRIYA_MODEL_STATE", "/var/lib/zoomriya-model"),
		Server:       env("ZOOMRIYA_MODEL_SERVER", "/usr/lib/zoomriya-model/llama-server"),
		ServerSocket: env("ZOOMRIYA_MODEL_SERVER_SOCKET", "/run/zoomriya-model/llama.sock"),
		Context:      context,
		Slots:        slots,
		Members:      min(members, slots),
		Cache:        cache,
		Lock:         env("ZOOMRIYA_MODEL_MLOCK", "true") != "false",
		GPULayers:    gpu,
		Preload:      env("ZOOMRIYA_MODEL_PRELOAD", "true") != "false",
		Draft:        draft,
	}
}

func main() {
	log.SetFlags(0)
	cfg := configFromEnv()
	engine := NewEngine(cfg, startLlamaServer(cfg))
	engine.WarmUp = true
	idBase, idClient, err := localhttp.Client(cfg.IDAPI, 5*time.Second)
	if err != nil {
		log.Fatalf("ZOOMRIYA_ID_URL: %v", err)
	}
	auth := NewAuth(idBase + "/auth/jwks.json")
	auth.Client = idClient
	listener, err := localhttp.Listen(cfg.Socket)
	if err != nil {
		log.Fatalf("no socket to answer on: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.Preload {
		if file := engine.SelectedFile(); fileExists(filepath.Join(cfg.ModelsDir, file)) {
			if err := engine.StartLoading(file); err != nil {
				log.Printf("the model didn't start loading: %v", err)
			}
		} else {
			log.Printf("no model to load yet: %s isn't in %s", file, cfg.ModelsDir)
		}
	}

	// A model downloaded or copied later (box-desktop.md BD-17) is loaded as
	// soon as it's all there.
	go engine.WatchForModel(ctx, 10*time.Second)

	server := &http.Server{
		Handler:           NewAPI(engine, auth),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("zoomriya-model on %s", listener.Addr())
	err = server.Serve(listener)
	engine.Close()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// Fit: how many answers at once suit the box (H-5, model-faster.md §5).
type Fit struct{ Slots, Members int }

// settingsFor: from the box's memory and whether the model is on its
// graphics chip. Starting points, to be replaced by the M6's measurements
// (T-2, T-5): a CPU writes several answers at once less well than the chip.
func settingsFor(memory int64, chip bool) Fit {
	const gb = 1 << 30
	switch {
	case memory > 0 && memory < 12*gb:
		return Fit{Slots: 3, Members: 2}
	case !chip:
		return Fit{Slots: 4, Members: 2}
	case memory >= 28*gb:
		return Fit{Slots: 8, Members: 3}
	}
	return Fit{Slots: 6, Members: 3}
}

// memoryBytes: MemTotal from /proc/meminfo, or 0 when it can't be read.
func memoryBytes(path string) int64 {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if rest, ok := strings.CutPrefix(line, "MemTotal:"); ok {
			fields := strings.Fields(rest)
			if len(fields) >= 1 {
				kb, err := strconv.ParseInt(fields[0], 10, 64)
				if err == nil {
					return kb * 1024
				}
			}
		}
	}
	return 0
}
