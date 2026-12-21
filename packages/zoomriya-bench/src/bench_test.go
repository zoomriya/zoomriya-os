package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMembersFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "members")
	os.WriteFile(path, []byte("# test members\nemma pass one\n\nsam two\n"), 0o600)
	members, err := ReadMembers(path)
	if err != nil || len(members) != 2 || members[0] != (Member{"emma", "pass one"}) {
		t.Fatalf("%v %v", members, err)
	}
	os.WriteFile(path, []byte("emma\n"), 0o600)
	if _, err := ReadMembers(path); err == nil {
		t.Error("a line without a password was accepted")
	}
}

func TestThreeAskAtOnce(t *testing.T) {
	var asking, most atomic.Int32
	id := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/auth/login" || body["password"] != "pw" {
			w.WriteHeader(401)
			return
		}
		fmt.Fprintf(w, `{"access_token":"token-%s"}`, body["username"])
	}))
	defer id.Close()
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/complete/stream" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer token-") {
			w.WriteHeader(401)
			return
		}
		now := asking.Add(1)
		for {
			old := most.Load()
			if now <= old || most.CompareAndSwap(old, now) {
				break
			}
		}
		defer asking.Add(-1)
		time.Sleep(30 * time.Millisecond)
		for _, piece := range []string{"Rice ", "and ", "eggs."} {
			fmt.Fprintf(w, "{\"text\":%q}\n", piece)
			w.(http.Flusher).Flush()
			time.Sleep(10 * time.Millisecond)
		}
		fmt.Fprintln(w, `{"done":true}`)
	}))
	defer model.Close()
	members := []Member{{"emma", "pw"}, {"sam", "pw"}, {"maya", "pw"}}
	asked, err := Load(context.Background(), Services{ID: id.URL, Model: model.URL}, members, 3)
	if err != nil {
		t.Fatal(err)
	}
	if most.Load() != 3 {
		t.Errorf("at most %d asked at the same time", most.Load())
	}
	s := Summarise(asked)
	if s.Failed != 0 || s.Askers != 3 || s.SlowestFirst < 0.02 || asked[0].Pieces != 3 || asked[0].Words != 3 {
		t.Errorf("%+v %+v", s, asked[0])
	}
	if _, err := Load(context.Background(), Services{ID: id.URL, Model: model.URL}, []Member{{"emma", "wrong"}}, 1); err == nil {
		t.Error("a wrong password went through")
	}
	if _, err := Load(context.Background(), Services{ID: id.URL, Model: model.URL}, members, 5); err == nil {
		t.Error("5 asked for with 3 members")
	}
}

func TestAVariantIsADropIn(t *testing.T) {
	got := DropIn(Variant{"slots-8-q8", []string{"ZOOMRIYA_MODEL_SLOTS=8", "ZOOMRIYA_MODEL_CACHE=q8_0"}})
	want := "# zoomriya-bench model: slots-8-q8\n[Service]\nEnvironment=ZOOMRIYA_MODEL_SLOTS=8\nEnvironment=ZOOMRIYA_MODEL_CACHE=q8_0\n"
	if got != want {
		t.Errorf("%q", got)
	}
}

func write(t *testing.T, root, path, text string) {
	t.Helper()
	full := filepath.Join(root, path)
	os.MkdirAll(filepath.Dir(full), 0o755)
	os.WriteFile(full, []byte(text), 0o644)
}

func TestSensorsFromTheKernel(t *testing.T) {
	root := t.TempDir()
	write(t, root, "sys/class/hwmon/hwmon0/name", "k10temp\n")
	write(t, root, "sys/class/hwmon/hwmon0/temp1_input", "71250\n")
	write(t, root, "sys/class/hwmon/hwmon0/temp1_label", "Tctl\n")
	write(t, root, "sys/class/hwmon/hwmon1/name", "amdgpu\n")
	write(t, root, "sys/class/hwmon/hwmon1/temp1_input", "64000\n")
	write(t, root, "sys/class/hwmon/hwmon1/fan1_input", "2100\n")
	write(t, root, "sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq", "4000000\n")
	write(t, root, "sys/devices/system/cpu/cpu1/cpufreq/scaling_cur_freq", "3000000\n")
	write(t, root, "sys/class/drm/card0/device/gpu_busy_percent", "87\n")
	write(t, root, "sys/class/drm/card0/device/mem_info_gtt_used", fmt.Sprint(3<<30))
	s := ReadSensors(root)
	if s.Temperatures["k10temp Tctl"] != 71.25 || s.Temperatures["amdgpu temp1"] != 64 || s.Hottest() != 71.25 {
		t.Errorf("temperatures %v", s.Temperatures)
	}
	if s.ClockMHz != 3500 || s.GraphicsBusy != 87 || s.GTTUsedMB != 3072 || s.Fans["amdgpu fan1"] != 2100 {
		t.Errorf("%+v", s)
	}
}

// stick: one SMBIOS type 17 structure, its strings after it.
func stick(sizeMB, speed, configured int, slot, maker, part string) []byte {
	f := make([]byte, 0x22)
	f[0], f[1] = 17, 0x22
	binary.LittleEndian.PutUint16(f[0x0C:], uint16(sizeMB))
	f[0x10], f[0x17], f[0x1A] = 1, 2, 3
	binary.LittleEndian.PutUint16(f[0x15:], uint16(speed))
	binary.LittleEndian.PutUint16(f[0x20:], uint16(configured))
	return append(f, []byte(slot+"\x00"+maker+"\x00"+part+"\x00\x00")...)
}

func TestMemorySticksFromTheFirmware(t *testing.T) {
	bios := append([]byte{0, 0x18}, make([]byte, 0x16)...) // type 0, no strings
	bios = append(bios, 0, 0)
	empty := stick(0, 0, 0, "DIMM 1", "", "")
	table := append(append(append(bios, stick(16384, 5600, 4800, "DIMM 0", "Crucial", "CT16G56C46S5")...), empty...), 127, 4, 0, 0, 0, 0)
	sticks := Sticks(table)
	if len(sticks) != 1 || sticks[0] != (Stick{"DIMM 0", 16384, 5600, 4800, "Crucial", "CT16G56C46S5"}) {
		t.Fatalf("%+v", sticks)
	}
	if Sticks([]byte{17, 2}) != nil {
		t.Error("a broken table gave sticks")
	}
}

func TestFileVariants(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"gemma-4-E2B-it-Q4_K_M.gguf", "mmproj-gemma-4-E2B-it-BF16.gguf",
		"drafter-gemma-4-E2B-it-Q4_K_M.gguf", "gemma-4-E4B-it-Q4_K_M.gguf", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, v := range FileVariants(dir) {
		got = append(got, v.Name+" "+strings.Join(v.Env, " "))
	}
	want := []string{
		"file-gemma-4-E2B-it-Q4_K_M ZOOMRIYA_MODEL_FILE=gemma-4-E2B-it-Q4_K_M.gguf ZOOMRIYA_MODEL_DRAFT=0",
		"file-gemma-4-E2B-it-Q4_K_M-draft-1 ZOOMRIYA_MODEL_FILE=gemma-4-E2B-it-Q4_K_M.gguf ZOOMRIYA_MODEL_DRAFT=1",
		"file-gemma-4-E2B-it-Q4_K_M-draft-2 ZOOMRIYA_MODEL_FILE=gemma-4-E2B-it-Q4_K_M.gguf ZOOMRIYA_MODEL_DRAFT=2",
		"file-gemma-4-E4B-it-Q4_K_M ZOOMRIYA_MODEL_FILE=gemma-4-E4B-it-Q4_K_M.gguf ZOOMRIYA_MODEL_DRAFT=0",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("FileVariants:\n%s", strings.Join(got, "\n"))
	}
}

// Each member signs in once and reuses the token; a 429 is waited out as
// Retry-After says, not a failure (ZOOMRIYA ID: 10 sign-ins a minute).
func TestSignInOnceAndWaitOn429(t *testing.T) {
	var logins atomic.Int32
	id := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if logins.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"access_token":"t"}`)
	}))
	defer id.Close()
	s := Services{ID: id.URL}
	for range 3 {
		if token, err := s.signIn(context.Background(), Member{"noah", "pw"}); err != nil || token != "t" {
			t.Fatalf("token %q, %v", token, err)
		}
	}
	if logins.Load() != 2 {
		t.Errorf("%d sign-ins, want 2 (one refused, one kept)", logins.Load())
	}
}
