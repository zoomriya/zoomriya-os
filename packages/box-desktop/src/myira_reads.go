// What Myira's reading tools say (myira_tools.go): the box's logs,
// notifications, devices and remote access, short enough for the small model
// and with times in the box's own time zone.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// mostEntries: of a log, what Myira reads, the newest first.
const mostEntries = 25

func textArg(args map[string]any, name string) string {
	s, _ := args[name].(string)
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	return s
}

// logTool: one of Log Center's logs, searched when the question names something.
func logTool(kind string) func(s *Server, by string, args map[string]any) (any, error) {
	return func(s *Server, by string, args map[string]any) (any, error) {
		fields := map[string]any{"kind": kind}
		search := textArg(args, "search")
		if search != "" {
			fields["search"] = search
		}
		if kind == "system" {
			fields["priority"] = "errors"
			if level := textArg(args, "level"); level == "warnings" || level == "everything" {
				fields["priority"] = level
			}
		}
		answer, err := s.askAgent(by, "logs", fields)
		if err != nil {
			return nil, err
		}
		got, _ := answer.(map[string]any)
		found, _ := got["entries"].([]any)
		if len(found) == 0 && search != "" {
			// A word of the question that isn't in the log ("yesterday"):
			// the newest, for Myira to read the times herself.
			delete(fields, "search")
			if answer, err = s.askAgent(by, "logs", fields); err != nil {
				return nil, err
			}
			got, _ = answer.(map[string]any)
			found, _ = got["entries"].([]any)
		}
		entries := []any{}
		for _, e := range found {
			entry, ok := e.(map[string]any)
			if !ok {
				continue
			}
			if len(entries) == mostEntries {
				break
			}
			short := map[string]any{}
			for _, k := range []string{"time", "level", "source", "message", "by"} {
				if v, ok := entry[k]; ok && v != "" {
					short[k] = v
				}
			}
			if m, _ := short["message"].(string); len([]rune(m)) > 300 {
				short["message"] = string([]rune(m)[:300]) + "…"
			}
			entries = append(entries, short)
		}
		out := map[string]any{"now": time.Now().UTC().Format(time.RFC3339), "entries": entries, "newest_first": true}
		if len(entries) == 0 {
			out["note"] = "Nothing here."
		} else if len(found) > len(entries) || got["more"] == true {
			out["note"] = "Only the newest are here; Log Center has the rest."
		}
		return out, nil
	}
}

func notificationsTool(s *Server, by string, _ map[string]any) (any, error) {
	answer, err := s.askAgent(by, "notifications", nil)
	if err != nil {
		return nil, err
	}
	got, _ := answer.(map[string]any)
	found, _ := got["notifications"].([]any)
	entries := []any{}
	for i := len(found) - 1; i >= 0 && len(entries) < mostEntries; i-- {
		if n, ok := found[i].(map[string]any); ok {
			entries = append(entries, map[string]any{"time": n["time"], "level": n["level"], "message": n["message"]})
		}
	}
	return map[string]any{"notifications": entries}, nil
}

// connectGet reads one of connectd's answers; connectAsk also changes something.
func (s *Server) connectGet(path string, into any) error {
	return s.connectAsk(http.MethodGet, path, nil, into)
}

func (s *Server) connectAsk(method, path string, body io.Reader, into any) error {
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", s.Cfg.Connect)
		},
	}}
	request, err := http.NewRequest(method, "http://connectd"+path, body)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("remote access isn't answering on the box")
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		return fmt.Errorf("remote access isn't answering on the box")
	}
	if into == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(into)
}

// remoteTool: paired devices, and how the box is reached from away. Only what
// Control Panel's pages say: no addresses, and no way through by name.
func remoteTool(s *Server, _ string, _ map[string]any) (any, error) {
	var status struct {
		Away  bool `json:"away"`
		Reach struct {
			PortMapped *string  `json:"port_mapped"`
			IPv6       []string `json:"ipv6"`
			DoubleNAT  *bool    `json:"double_nat"`
		} `json:"reach"`
	}
	if err := s.connectGet("/v1/status", &status); err != nil {
		return nil, err
	}
	var devices []struct {
		Name      string `json:"name"`
		PairedAt  int64  `json:"paired_at"`
		LastSeen  int64  `json:"last_seen"`
		Connected bool   `json:"connected"`
		Laptop    bool   `json:"laptop"`
	}
	if err := s.connectGet("/v1/devices", &devices); err != nil {
		return nil, err
	}
	double := status.Reach.DoubleNAT != nil && *status.Reach.DoubleNAT
	how := "Paired phones and laptops can connect, but it may take a few seconds. Control Panel > Remote access says what would make it faster."
	switch {
	case !status.Away:
		how = "Paired phones and laptops reach the box on the home network only."
	case status.Reach.PortMapped != nil && !double:
		how = "Reached directly from anywhere."
	case len(status.Reach.IPv6) > 0:
		how = "Reached directly over IPv6; a few seconds slower from other networks."
	}
	listed := []any{}
	stamp := func(at int64) any {
		if at <= 0 {
			return "never"
		}
		return time.Unix(at, 0).UTC().Format(time.RFC3339)
	}
	for _, d := range devices {
		kind := "phone"
		if d.Laptop {
			kind = "laptop"
		}
		listed = append(listed, map[string]any{"name": d.Name, "kind": kind, "connected_now": d.Connected,
			"paired": stamp(d.PairedAt), "last_connected": stamp(d.LastSeen)})
	}
	return map[string]any{"remote_access_on": status.Away, "how_the_box_is_reached": how, "paired_devices": listed}, nil
}

// boxZone: the time zone the box is set to.
func (s *Server) boxZone(by string) *time.Location {
	if answer, p := s.Agent.Ask(by, "setup-status", nil); p == nil {
		if name, _ := answer["zone"].(string); name != "" {
			if zone, err := time.LoadLocation(name); err == nil {
				return zone
			}
		}
	}
	return time.Local
}

// hasTime and localTimes: every full time in a tool's answer as the box's
// clock says it ("2026-12-18 08:07"), so the model never works one out.
func hasTime(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for _, inner := range x {
			if hasTime(inner) {
				return true
			}
		}
	case []any:
		for _, inner := range x {
			if hasTime(inner) {
				return true
			}
		}
	case string:
		_, err := time.Parse(time.RFC3339, x)
		return err == nil
	}
	return false
}

func localTimes(v any, zone *time.Location) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, inner := range x {
			out[k] = localTimes(inner, zone)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, inner := range x {
			out[i] = localTimes(inner, zone)
		}
		return out
	case string:
		if at, err := time.Parse(time.RFC3339, x); err == nil {
			return at.In(zone).Format("2006-01-02 15:04")
		}
	}
	return v
}
