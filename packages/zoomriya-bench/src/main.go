// zoomriya-bench: speed, memory and heat tests for prototypes
// (docs/model-faster.md §8). Test images only, never a family's box.
//
//	zoomriya-bench all        every test below, results in /data/bench/<date>/
//	zoomriya-bench load N     N test members ask at once (1, 3, 5, 10)
//	zoomriya-bench heat [M]   M minutes (30) of 3 askers: temperature, clock, speed
//	zoomriya-bench model      slots and cache types compared (T-5, T-7)
//	zoomriya-bench cold       the first answer after a restart (T-9)
//
// The test members are in /etc/zoomriya-bench/members ("username password" a
// line, made at the box's first setup on a test build), and ask through the
// model service as the apps do, signed in to ZOOMRIYA ID.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const usage = `zoomriya-bench all | load N | heat [minutes] | model [files] | cold`

type bench struct {
	services Services
	members  []Member
	out      string // the results folder
	root     string // "/" on the box
	log      func(format string, args ...any)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	members, err := ReadMembers(env("ZOOMRIYA_BENCH_MEMBERS", "/etc/zoomriya-bench/members"))
	if err != nil {
		fail(err)
	}
	b := &bench{
		services: Services{
			ID:    env("ZOOMRIYA_ID_URL", "unix:id.sock:/id/api/v1"),
			Model: env("ZOOMRIYA_MODEL_URL", "unix:model.sock:/myira/api/v1"),
		},
		members: members,
		out:     filepath.Join(env("ZOOMRIYA_BENCH_RESULTS", "/data/bench"), time.Now().Format("2006-01-02-1504")),
		root:    "/",
		log:     func(f string, a ...any) { fmt.Printf(f+"\n", a...) },
	}
	if err := os.MkdirAll(b.out, 0o755); err != nil {
		fail(err)
	}
	box := ReadBox(b.root)
	if out, err := exec.Command("systemctl", "show", "-P", "Environment", "zoomriya-model.service").Output(); err == nil {
		box.ModelEnv = strings.TrimSpace(string(out))
	}
	b.save("box.json", box)
	switch os.Args[1] {
	case "all":
		err = b.all(ctx)
	case "load":
		n := 3
		if len(os.Args) > 2 {
			n, err = strconv.Atoi(os.Args[2])
			if err != nil || n < 1 {
				fail(fmt.Errorf("load N: N is how many members ask at once"))
			}
		}
		_, err = b.load(ctx, n, "load")
	case "heat":
		minutes := 30
		if len(os.Args) > 2 {
			minutes, _ = strconv.Atoi(os.Args[2])
		}
		err = b.heat(ctx, time.Duration(max(1, minutes))*time.Minute)
	case "model":
		// "model files": only the model files, not the service's settings.
		err = b.model(ctx, len(os.Args) > 2 && os.Args[2] == "files")
	case "cold":
		err = b.cold(ctx)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fail(err)
	}
	b.log("Results in %s", b.out)
	if usb := copyToUSB(b.out); usb != "" {
		b.log("Copied to the USB stick: %s", usb)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "zoomriya-bench:", err)
	os.Exit(1)
}

func (b *bench) save(name string, v any) {
	raw, _ := json.MarshalIndent(v, "", "  ")
	_ = os.WriteFile(filepath.Join(b.out, name), append(raw, '\n'), 0o644)
}

// load: n at once, the sensors before and after, saved as <name>-<n>.json.
func (b *bench) load(ctx context.Context, n int, name string) (Summary, error) {
	before := ReadSensors(b.root)
	asked, err := Load(ctx, b.services, b.members, n)
	if err != nil {
		return Summary{}, err
	}
	after := ReadSensors(b.root)
	s := Summarise(asked)
	b.save(fmt.Sprintf("%s-%d.json", name, n), map[string]any{
		"summary": s, "asked": asked, "sensors_before": before, "sensors_after": after,
		"model_memory_mb": serviceMemoryMB(),
	})
	b.log("%d at once: first words %.2f s (slowest %.2f s), %.1f pieces/s each, %.1f in all, %d failed, %.0f °C",
		n, s.AverageFirst, s.SlowestFirst, s.AveragePerSec, s.TotalPerSecond, s.Failed, after.Hottest())
	return s, nil
}

func (b *bench) all(ctx context.Context) error {
	if err := b.cold(ctx); err != nil {
		return err
	}
	for _, n := range append(append([]int{}, FamilySizes...), 10) {
		if n > len(b.members) {
			b.log("%d at once: skipped, only %d test members", n, len(b.members))
			continue
		}
		if _, err := b.load(ctx, n, "load"); err != nil {
			return err
		}
	}
	if err := b.model(ctx, false); err != nil {
		return err
	}
	return b.heat(ctx, 30*time.Minute)
}

// heat: 3 askers again and again, the sensors every 10 s (T-10).
func (b *bench) heat(ctx context.Context, how time.Duration) error {
	type sample struct {
		At      float64 `json:"at_s"`
		Sensors Sensors `json:"sensors"`
		Speed   float64 `json:"pieces_per_s,omitempty"`
	}
	var samples []sample
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, how)
	defer cancel()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	speeds := make(chan float64, 16)
	go func() {
		for ctx.Err() == nil {
			asked, err := Load(ctx, b.services, b.members, min(3, len(b.members)))
			if err != nil {
				return
			}
			speeds <- Summarise(asked).AveragePerSec
		}
	}()
	last := 0.0
	for {
		select {
		case <-ctx.Done():
			b.save("heat.json", samples)
			if len(samples) > 0 {
				first, end := samples[0], samples[len(samples)-1]
				b.log("heat: %.0f → %.0f °C, %.0f → %.0f MHz over %s",
					first.Sensors.Hottest(), end.Sensors.Hottest(), first.Sensors.ClockMHz, end.Sensors.ClockMHz, how)
			}
			return nil
		case s := <-speeds:
			last = s
		case <-tick.C:
			samples = append(samples, sample{At: seconds(time.Since(start)), Sensors: ReadSensors(b.root), Speed: last})
		}
	}
}

// Variant: one setting of the model service to compare.
type Variant struct {
	Name string
	Env  []string
}

var Variants = []Variant{
	{"slots-4-q8", []string{"ZOOMRIYA_MODEL_SLOTS=4", "ZOOMRIYA_MODEL_CACHE=q8_0"}},
	{"slots-6-q8", []string{"ZOOMRIYA_MODEL_SLOTS=6", "ZOOMRIYA_MODEL_CACHE=q8_0"}},
	{"slots-8-q8", []string{"ZOOMRIYA_MODEL_SLOTS=8", "ZOOMRIYA_MODEL_CACHE=q8_0"}},
	{"slots-6-f16", []string{"ZOOMRIYA_MODEL_SLOTS=6", "ZOOMRIYA_MODEL_CACHE=f16"}},
	{"slots-6-ctx-32k", []string{"ZOOMRIYA_MODEL_SLOTS=6", "ZOOMRIYA_MODEL_CONTEXT=32768"}},
	{"cpu-only", []string{"ZOOMRIYA_MODEL_GPU_LAYERS=0"}},
}

// FamilySizes: how many ask at once, for each size of family the box is for
// (two to six people) and one alone; 10 once more in "all", above the range.
var FamilySizes = []int{1, 2, 3, 4, 5, 6}

const (
	modelDir    = "/data/models/llms"
	modelChoice = "/var/lib/zoomriya-model/model.json" // zoomriya-model's saved choice
)

// FileVariants: each model file in dir (H-4: E2B and E4B, Q4_K_M, QAT Q4_0,
// UD-Q4_K_XL…) with the service's own settings, then with its drafter 1 and
// 2 ahead where drafter-<file> is beside it (S-1). Vision and drafter files
// are not models of their own.
func FileVariants(dir string) []Variant {
	entries, _ := os.ReadDir(dir)
	var out []Variant
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".gguf") ||
			strings.HasPrefix(name, "mmproj-") || strings.HasPrefix(name, "drafter-") {
			continue
		}
		file := "ZOOMRIYA_MODEL_FILE=" + name
		short := strings.TrimSuffix(name, ".gguf")
		// Without its drafter, said so: the service drafts 2 ahead by default.
		out = append(out, Variant{"file-" + short, []string{file, "ZOOMRIYA_MODEL_DRAFT=0"}})
		if _, err := os.Stat(filepath.Join(dir, "drafter-"+name)); err == nil {
			out = append(out,
				Variant{"file-" + short + "-draft-1", []string{file, "ZOOMRIYA_MODEL_DRAFT=1"}},
				Variant{"file-" + short + "-draft-2", []string{file, "ZOOMRIYA_MODEL_DRAFT=2"}})
		}
	}
	return out
}

const dropIn = "/run/systemd/system/zoomriya-model.service.d/zoomriya-bench.conf"

// DropIn: the unit's settings for a variant (gone at the next restart of the box).
func DropIn(v Variant) string {
	var b strings.Builder
	b.WriteString("# zoomriya-bench model: " + v.Name + "\n[Service]\n")
	for _, e := range v.Env {
		b.WriteString("Environment=" + e + "\n")
	}
	return b.String()
}

// model: each variant, 1 to 6 at once (T-5, T-7), and the 10 questions one
// by one with their answers kept (the 10 rule checks, read by a person); the
// service's own settings again at the end.
func (b *bench) model(ctx context.Context, filesOnly bool) error {
	// An admin's choice of model would win over each variant's file: set
	// aside while the variants run, back at the end.
	setAside := os.Rename(modelChoice, modelChoice+".bench") == nil
	if setAside {
		b.log("The admin's choice of model set aside until the end")
	}
	defer func() {
		if setAside {
			_ = os.Rename(modelChoice+".bench", modelChoice)
		}
		_ = os.Remove(dropIn)
		_ = restartModel(context.Background())
	}()
	results := map[string]map[string]Summary{}
	variants := append(append([]Variant{}, Variants...), FileVariants(modelDir)...)
	if filesOnly {
		variants = FileVariants(modelDir)
	}
	for _, v := range variants {
		if err := os.MkdirAll(filepath.Dir(dropIn), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dropIn, []byte(DropIn(v)), 0o644); err != nil {
			return fmt.Errorf("the model service's settings (run as root): %w", err)
		}
		if err := restartModel(ctx); err != nil {
			return err
		}
		if _, err := b.firstAnswer(ctx); err != nil {
			b.log("%s: no answer (%v)", v.Name, err)
			continue
		}
		results[v.Name] = map[string]Summary{}
		for _, n := range FamilySizes {
			if n > len(b.members) {
				break
			}
			s, err := b.load(ctx, n, "model-"+v.Name)
			if err != nil {
				return err
			}
			results[v.Name][strconv.Itoa(n)] = s
		}
		if err := b.answers(ctx, "answers-"+v.Name); err != nil {
			return err
		}
	}
	b.save("model.json", results)
	return nil
}

// answers: the first test member asks each question in turn, alone, so the
// answers can be compared between model files; saved as <name>.json.
func (b *bench) answers(ctx context.Context, name string) error {
	token, err := b.services.signIn(ctx, b.members[0])
	if err != nil {
		return err
	}
	all := make([]Asked, 0, len(Questions))
	for _, q := range Questions {
		a := b.services.ask(ctx, token, q)
		a.Member = b.members[0].Username
		all = append(all, a)
	}
	s := Summarise(all)
	b.save(name+".json", map[string]any{"summary": s, "asked": all})
	b.log("%s: 10 questions one by one, %.1f pieces/s, %d failed", name, s.AveragePerSec, s.Failed)
	return nil
}

func restartModel(ctx context.Context) error {
	for _, args := range [][]string{{"daemon-reload"}, {"restart", "zoomriya-model.service"}} {
		if out, err := exec.CommandContext(ctx, "systemctl", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	return nil
}

// firstAnswer: how long until one member gets an answer, asking again
// until the model is loaded (at most 10 minutes).
func (b *bench) firstAnswer(ctx context.Context) (float64, error) {
	start := time.Now()
	deadline := start.Add(10 * time.Minute)
	for time.Now().Before(deadline) {
		asked, err := Load(ctx, b.services, b.members, 1)
		if err == nil && asked[0].Error == "" {
			return seconds(time.Since(start)), nil
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return 0, fmt.Errorf("no answer within 10 minutes")
}

// cold: the first answer after a restart, then after a quiet minute (T-9).
func (b *bench) cold(ctx context.Context) error {
	if err := restartModel(ctx); err != nil {
		return err
	}
	afterRestart, err := b.firstAnswer(ctx)
	if err != nil {
		return err
	}
	b.log("after a restart: an answer in %.1f s", afterRestart)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Minute):
	}
	quiet, err := b.load(ctx, 1, "after-quiet")
	if err != nil {
		return err
	}
	b.save("cold.json", map[string]any{"after_restart_s": afterRestart, "after_quiet_minute": quiet})
	return nil
}

// serviceMemoryMB: the model service's memory as systemd counts it
// (llama-server included), for MemoryMax (T-6).
func serviceMemoryMB() int64 {
	out, err := exec.Command("systemctl", "show", "-P", "MemoryCurrent", "zoomriya-model.service").Output()
	if err != nil {
		return 0
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0
	}
	return v >> 20
}

// copyToUSB: the results onto the first USB stick's first partition, if
// one is plugged in; its folder on the stick, or "".
func copyToUSB(results string) string {
	parts, _ := filepath.Glob("/dev/disk/by-id/usb-*-part1")
	if len(parts) == 0 {
		return ""
	}
	mount := "/run/zoomriya-bench/usb"
	if os.MkdirAll(mount, 0o700) != nil {
		return ""
	}
	if exec.Command("mount", parts[0], mount).Run() != nil {
		return ""
	}
	defer exec.Command("umount", mount).Run()
	to := filepath.Join(mount, "zoomriya-bench", filepath.Base(results))
	if exec.Command("cp", "-r", results, to).Run() != nil {
		if os.MkdirAll(filepath.Dir(to), 0o755) != nil || exec.Command("cp", "-r", results, to).Run() != nil {
			return ""
		}
	}
	_ = exec.Command("sync").Run()
	return to
}
