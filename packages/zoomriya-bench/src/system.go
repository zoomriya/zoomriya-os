package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Sensors: what the kernel says now (model-faster.md T-6, T-10): every
// temperature it knows, fans, the CPU's clock and the graphics chip's
// memory and load. Read from /sys, no tool needed.
type Sensors struct {
	Temperatures map[string]float64 `json:"temperatures_c"`
	Fans         map[string]int     `json:"fans_rpm,omitempty"`
	ClockMHz     float64            `json:"cpu_clock_mhz"`
	GraphicsBusy int                `json:"graphics_busy_percent,omitempty"`
	VRAMUsedMB   int64              `json:"graphics_vram_used_mb,omitempty"`
	GTTUsedMB    int64              `json:"graphics_gtt_used_mb,omitempty"`
}

func readInt(path string) (int64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	return v, err == nil
}

func readText(path string) string {
	raw, _ := os.ReadFile(path)
	return strings.TrimSpace(string(raw))
}

// ReadSensors reads under root ("/" on the box; a folder in tests).
func ReadSensors(root string) Sensors {
	s := Sensors{Temperatures: map[string]float64{}, Fans: map[string]int{}}
	chips, _ := filepath.Glob(filepath.Join(root, "sys/class/hwmon/hwmon*"))
	for _, chip := range chips {
		name := readText(filepath.Join(chip, "name"))
		temps, _ := filepath.Glob(filepath.Join(chip, "temp*_input"))
		for _, t := range temps {
			if v, ok := readInt(t); ok {
				label := readText(strings.TrimSuffix(t, "_input") + "_label")
				key := name
				if label != "" {
					key += " " + label
				} else {
					key += " " + strings.TrimSuffix(filepath.Base(t), "_input")
				}
				s.Temperatures[key] = float64(v) / 1000
			}
		}
		fans, _ := filepath.Glob(filepath.Join(chip, "fan*_input"))
		for _, f := range fans {
			if v, ok := readInt(f); ok {
				s.Fans[name+" "+strings.TrimSuffix(filepath.Base(f), "_input")] = int(v)
			}
		}
	}
	clocks, _ := filepath.Glob(filepath.Join(root, "sys/devices/system/cpu/cpu[0-9]*/cpufreq/scaling_cur_freq"))
	var sum int64
	n := 0
	for _, c := range clocks {
		if v, ok := readInt(c); ok {
			sum += v
			n++
		}
	}
	if n > 0 {
		s.ClockMHz = round(float64(sum) / float64(n) / 1000)
	}
	cards, _ := filepath.Glob(filepath.Join(root, "sys/class/drm/card[0-9]/device"))
	for _, card := range cards {
		if v, ok := readInt(filepath.Join(card, "gpu_busy_percent")); ok {
			s.GraphicsBusy = int(v)
		}
		if v, ok := readInt(filepath.Join(card, "mem_info_vram_used")); ok {
			s.VRAMUsedMB = v >> 20
		}
		if v, ok := readInt(filepath.Join(card, "mem_info_gtt_used")); ok {
			s.GTTUsedMB = v >> 20
		}
	}
	return s
}

// Hottest: the highest temperature, for the summary.
func (s Sensors) Hottest() float64 {
	hottest := 0.0
	for _, t := range s.Temperatures {
		hottest = max(hottest, t)
	}
	return hottest
}

// Stick: one memory stick, as the firmware lists it (SMBIOS type 17).
type Stick struct {
	Slot         string `json:"slot"`
	SizeMB       int    `json:"size_mb"`
	SpeedMTs     int    `json:"speed_mts"`
	ConfiguredMT int    `json:"configured_speed_mts"`
	Maker        string `json:"maker"`
	Part         string `json:"part"`
}

// Box: what the results were measured on.
type Box struct {
	Board      string  `json:"board"`
	BIOS       string  `json:"bios"`
	BIOSDate   string  `json:"bios_date"`
	CPU        string  `json:"cpu"`
	MemoryMB   int64   `json:"memory_mb"`
	Sticks     []Stick `json:"memory_sticks"`
	Kernel     string  `json:"kernel"`
	Image      string  `json:"image"`
	ModelEnv   string  `json:"model_settings"`
	DualMemory bool    `json:"dual_channel_likely"`
}

func ReadBox(root string) Box {
	dmi := filepath.Join(root, "sys/class/dmi/id")
	b := Box{
		Board:    strings.TrimSpace(readText(filepath.Join(dmi, "board_vendor")) + " " + readText(filepath.Join(dmi, "board_name"))),
		BIOS:     readText(filepath.Join(dmi, "bios_version")),
		BIOSDate: readText(filepath.Join(dmi, "bios_date")),
		Kernel:   readText(filepath.Join(root, "proc/sys/kernel/osrelease")),
	}
	for _, line := range strings.Split(readText(filepath.Join(root, "proc/cpuinfo")), "\n") {
		if rest, ok := strings.CutPrefix(line, "model name"); ok {
			b.CPU = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), ":"))
			break
		}
	}
	for _, line := range strings.Split(readText(filepath.Join(root, "proc/meminfo")), "\n") {
		if rest, ok := strings.CutPrefix(line, "MemTotal:"); ok {
			if f := strings.Fields(rest); len(f) > 0 {
				kb, _ := strconv.ParseInt(f[0], 10, 64)
				b.MemoryMB = kb / 1024
			}
		}
	}
	for _, line := range strings.Split(readText(filepath.Join(root, "etc/os-release")), "\n") {
		if v, ok := strings.CutPrefix(line, "IMAGE_VERSION="); ok {
			b.Image = strings.Trim(v, `"`)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "sys/firmware/dmi/tables/DMI"))
	if err == nil {
		b.Sticks = Sticks(raw)
	}
	b.DualMemory = len(b.Sticks) >= 2
	return b
}

// Sticks reads the memory devices (type 17) from the raw SMBIOS table. An
// empty slot (size 0) is left out.
func Sticks(table []byte) []Stick {
	var sticks []Stick
	for i := 0; i+4 <= len(table); {
		kind, length := table[i], int(table[i+1])
		if length < 4 || i+length > len(table) {
			break
		}
		formatted := table[i : i+length]
		// The strings follow, each ending in 0, the set ending in 00.
		j := i + length
		var strs []string
		for j < len(table) {
			end := bytesIndexZero(table[j:])
			if end < 0 {
				j = len(table)
				break
			}
			if end == 0 {
				j++
				break
			}
			strs = append(strs, string(table[j:j+end]))
			j += end + 1
		}
		if len(strs) == 0 && j < len(table) && table[j] == 0 {
			j++
		}
		str := func(at int) string {
			if at >= len(formatted) || formatted[at] == 0 || int(formatted[at]) > len(strs) {
				return ""
			}
			return strings.TrimSpace(strs[formatted[at]-1])
		}
		word := func(at int) int {
			if at+2 > len(formatted) {
				return 0
			}
			return int(binary.LittleEndian.Uint16(formatted[at:]))
		}
		if kind == 127 {
			break
		}
		if kind == 17 && length >= 0x15 {
			size := word(0x0C)
			mb := 0
			switch {
			case size == 0 || size == 0xFFFF:
				mb = 0
			case size == 0x7FFF && length >= 0x20:
				mb = int(binary.LittleEndian.Uint32(formatted[0x1C:]))
			case size&0x8000 != 0:
				mb = (size & 0x7FFF) / 1024
			default:
				mb = size
			}
			if mb > 0 {
				sticks = append(sticks, Stick{
					Slot: str(0x10), SizeMB: mb, SpeedMTs: word(0x15),
					ConfiguredMT: word(0x20), Maker: str(0x17), Part: str(0x1A),
				})
			}
		}
		i = j
	}
	sort.Slice(sticks, func(a, b int) bool { return sticks[a].Slot < sticks[b].Slot })
	return sticks
}

func bytesIndexZero(b []byte) int {
	for i, c := range b {
		if c == 0 {
			return i
		}
	}
	return -1
}

func (s Stick) String() string {
	return fmt.Sprintf("%s: %d MB at %d MT/s (%s %s)", s.Slot, s.SizeMB, s.ConfiguredMT, s.Maker, s.Part)
}
