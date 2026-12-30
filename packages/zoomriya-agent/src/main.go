// zoomriya-agent: the one root helper ZOOMRIYA OS adds (design §7).
//
// Socket-activated on /run/zoomriya/agent.sock, mode 0660, group
// zoomriya-agent. Its clients are the box's own screen: the first setup and
// Box Desktop, which signs an admin in with ZOOMRIYA ID before it asks; the
// agent checks that the process connecting is root or in zoomriya-agent.
//
// Protocol: one JSON object per line in, one per line out
// ({"op": "status", "by": "<member>"} -> {"ok": true, ...} or
// {"ok": false, "error": "..."}), one request per connection. Changes are made
// one at a time, so two restores can never run together; requests that only
// look are answered beside them, so the desktop never waits for a long change.
// Every request goes into the audit log with who asked.
//
// `zoomriya-agent ask '<request>'` sends one request and prints the answer,
// for the VM tests and for support over SSH. `zoomriya-agent maintenance` is
// the maintenance hour's job (restarts.go); `zoomriya-agent network-undo
// <port>` puts back network settings that weren't kept (netconfig.go);
// `zoomriya-agent watch` writes the notifications (watch.go); `zoomriya-agent
// release-holds` lets go of the holds a restore left once Debian has a newer
// fix (holds.go); `zoomriya-agent ssh-apply` opens or closes SSH as advanced
// access says (access.go), and the console on the box's screen (console.go);
// `zoomriya-agent app-job install UPLOAD NAME BY` installs an app (apps.go);
// `zoomriya-agent carry-over OLD NEW` keeps the apps and their keys through a
// restore point or a reset (carryover.go); `zoomriya-agent backup-job
// run|restore` makes a backup or brings one back (backuprun.go).
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	socketPath = "/run/zoomriya/agent.sock"
	group      = "zoomriya-agent"
	// A request line is small; anything longer is refused.
	maxRequest  = 64 << 10
	readTimeout = 10 * time.Second
	// Requests answered at once; the next ones wait at the socket.
	maxAtOnce = 16
)

// changing: held by the one request that changes something.
var changing sync.Mutex

func main() {
	if len(os.Args) == 3 && os.Args[1] == "ask" {
		os.Exit(ask(os.Args[2]))
	}
	// Myira's model, downloaded as its own unit (model.go): before the check
	// for root, as it runs as zoomriya-model-fetch, never as root.
	if len(os.Args) == 3 && os.Args[1] == "model-fetch" {
		os.Exit(modelFetchJob(os.Args[2]))
	}
	// The model's files, for the factory build (scripts/factory-model.sh).
	if len(os.Args) == 3 && os.Args[1] == "model-files" {
		os.Exit(modelFilesList(os.Stdout, os.Args[2]))
	}
	if os.Geteuid() != 0 {
		log.Fatal("zoomriya-agent must run as root")
	}
	if len(os.Args) == 2 && os.Args[1] == "maintenance" {
		os.Exit(maintenance())
	}
	if len(os.Args) == 2 && os.Args[1] == "watch" {
		if err := NewAgent().watch(NewJournal()); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}
	if len(os.Args) == 2 && os.Args[1] == "disk-check" {
		if err := NewAgent().monthlyCheck(NewJournal()); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}
	if len(os.Args) == 2 && os.Args[1] == "factory-apps" {
		if err := NewAgent().factoryApps(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}
	// What stays through a restore point or a reset (restore-snapshot asks).
	if len(os.Args) == 4 && os.Args[1] == "carry-over" {
		os.Exit(carryOverMain(os.Args[2], os.Args[3]))
	}
	if len(os.Args) >= 2 && os.Args[1] == "app-job" {
		os.Exit(appJob(os.Args[2:]))
	}
	if len(os.Args) == 2 && os.Args[1] == "ssh-apply" {
		os.Exit(sshApplyJob())
	}
	if len(os.Args) == 2 && os.Args[1] == "internet-apply" {
		os.Exit(internetApplyJob())
	}
	if len(os.Args) == 2 && os.Args[1] == "certificate" {
		os.Exit(certificateJob())
	}
	// ZOOMRIYA OS's own update, as its own units (osupdate.go).
	if len(os.Args) == 3 && os.Args[1] == "os-update" {
		os.Exit(osUpdateJob(os.Args[2]))
	}
	if len(os.Args) == 2 && os.Args[1] == "release-holds" {
		os.Exit(releaseHolds())
	}
	// A backup, or bringing one back, as its own unit (backuprun.go).
	if len(os.Args) == 3 && os.Args[1] == "backup-job" {
		os.Exit(backupJobMain(os.Args[2:]))
	}
	// Myira's model, copied from a USB stick as its own unit (model.go).
	if len(os.Args) == 5 && os.Args[1] == "model-copy" {
		os.Exit(modelCopyJob(os.Args[2], os.Args[3], os.Args[4]))
	}
	if len(os.Args) == 3 && os.Args[1] == "network-undo" {
		os.Exit(networkUndo(os.Args[2]))
	}
	listener, err := listen()
	if err != nil {
		log.Fatal(err)
	}
	agent := NewAgent()
	audit := NewJournal()
	places := make(chan struct{}, maxAtOnce)
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Print(err)
			time.Sleep(100 * time.Millisecond) // out of files, say: not at full speed
			continue
		}
		places <- struct{}{}
		go func() {
			defer func() { <-places }()
			serve(agent, audit, conn.(*net.UnixConn), allowedPeer)
		}()
	}
}

// ask sends one request and prints the answer; it fails when the answer isn't ok.
func ask(request string) int {
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer conn.Close()
	if _, err := conn.Write([]byte(request + "\n")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	os.Stdout.Write(line)
	var resp Response
	if json.Unmarshal(line, &resp) != nil || resp["ok"] != true {
		return 1
	}
	return 0
}

// maintenance is zoomriya-maintenance.service's job at the maintenance hour.
func maintenance() int {
	agent := NewAgent()
	reasons := agent.restartReasons()
	restarted, err := agent.maintenance()
	audit := NewJournal()
	switch {
	case err != nil:
		audit.Record(AuditEntry{Op: "maintenance", By: "maintenance hour", Result: err.Error()})
		return 1
	case restarted:
		audit.Record(AuditEntry{Op: "maintenance", By: "maintenance hour", Result: "restarting for " + strings.Join(reasons, ", ")})
	}
	return 0
}

// networkUndo is the undo timer's job, two minutes after a change nobody kept.
func networkUndo(port string) int {
	audit := NewJournal()
	undone, err := NewAgent().networkUndo(port)
	if err != nil {
		audit.Record(AuditEntry{Op: "network-undo", By: "undo timer", Detail: port, Result: err.Error()})
		return 1
	}
	if undone {
		NewAgent().recordOSFiles()
		audit.Notify("network", "warning", "New network settings for "+port+" weren't kept, so the box went back to the ones from before.")
		audit.Record(AuditEntry{Op: "network-undo", By: "undo timer", Detail: port, Result: "put back the settings from before, as nobody kept the new ones"})
	}
	return 0
}

// listen takes the socket systemd passes (zoomriya-agent.socket), or opens one
// when started by hand.
func listen() (net.Listener, error) {
	if os.Getenv("LISTEN_PID") == strconv.Itoa(os.Getpid()) && os.Getenv("LISTEN_FDS") == "1" {
		return net.FileListener(os.NewFile(3, "zoomriya-agent.socket"))
	}
	_ = os.Remove(socketPath)
	return net.Listen("unix", socketPath)
}

// allowedPeer: root, or a member of zoomriya-agent.
func allowedPeer(cred *syscall.Ucred) bool {
	if cred.Uid == 0 {
		return true
	}
	g, err := user.LookupGroup(group)
	if err != nil {
		return false
	}
	if strconv.Itoa(int(cred.Gid)) == g.Gid {
		return true
	}
	u, err := user.LookupId(strconv.Itoa(int(cred.Uid)))
	if err != nil {
		return false
	}
	ids, err := u.GroupIds()
	if err != nil {
		return false
	}
	for _, id := range ids {
		if id == g.Gid {
			return true
		}
	}
	return false
}

func peerCred(conn *net.UnixConn) (*syscall.Ucred, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, err
	}
	var cred *syscall.Ucred
	var credErr error
	err = raw.Control(func(fd uintptr) {
		cred, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if err != nil {
		return nil, err
	}
	return cred, credErr
}

// serve answers one connection's one request.
func serve(agent *Agent, audit Auditor, conn *net.UnixConn, allowed func(*syscall.Ucred) bool) {
	defer conn.Close()
	reply := func(resp Response) {
		line, _ := json.Marshal(resp)
		_, _ = conn.Write(append(line, '\n'))
	}

	cred, err := peerCred(conn)
	if err != nil || !allowed(cred) {
		uid := -1
		if cred != nil {
			uid = int(cred.Uid)
		}
		audit.Record(AuditEntry{PeerUID: uid, Result: "refused: not allowed to ask"})
		reply(Response{"ok": false, "error": "Not allowed."})
		return
	}

	_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
	reader := bufio.NewReaderSize(conn, maxRequest)
	line, err := reader.ReadSlice('\n')
	if err != nil {
		audit.Record(AuditEntry{PeerUID: int(cred.Uid), Result: "refused: no complete request"})
		reply(Response{"ok": false, "error": "No complete request."})
		return
	}

	var req Request
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		audit.Record(AuditEntry{PeerUID: int(cred.Uid), Result: "refused: not a request"})
		reply(Response{"ok": false, "error": "Not a request this box understands."})
		return
	}

	readOnlyRequest := onlyLooks(req)
	if !readOnlyRequest {
		changing.Lock()
		defer changing.Unlock()
	}
	resp := answer(agent.Handle(req))
	result := "done"
	if resp["ok"] != true {
		result = fmt.Sprint(resp["error"])
	}
	entry := AuditEntry{ReadOnly: readOnlyRequest, Op: req.Op, By: req.By, PeerUID: int(cred.Uid), Result: result}
	if req.Number != nil {
		entry.Number = strconv.Itoa(*req.Number)
	}
	entry.Detail = detail(req)
	audit.Record(entry)
	if !readOnlyRequest && resp["ok"] == true && changesOSFiles[req.Op] {
		agent.recordOSFiles()
	}
	reply(resp)
}

// onlyLooks: the request changes nothing on the box.
func onlyLooks(req Request) bool {
	if readOnly[req.Op] || (req.Op == "maintenance-hour" && req.Hour == nil) {
		return true
	}
	if !readOnlyAction[req.Op] {
		return false
	}
	switch deref(req.Action) {
	case "", "list", "show", "read", "usb":
		return true
	}
	return false
}

// detail is what a change was about, for the audit log.
func detail(req Request) string {
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	switch req.Op {
	case "network-set":
		parts := []string{str(req.Link), str(req.Mode)}
		if str(req.Mode) == "fixed" {
			parts = append(parts, str(req.Address), "router "+str(req.Gateway), "DNS "+strings.Join(req.DNS, " "))
		}
		return strings.Join(parts, " ")
	case "maintenance-hour", "factory-reset", "storage-check", "keyboard-set", "os-update":
		return str(req.Hour) + str(req.Level) + str(req.Action) + str(req.Layout)
	case "time-zone-set":
		return str(req.Zone)
	case "clock-set":
		if req.On != nil && *req.On {
			return "automatic"
		}
		return strings.TrimSpace("by hand " + str(req.Time))
	case "held-release":
		return str(req.Package)
	case "advanced-access":
		return strings.TrimSpace(str(req.Action) + " " + str(req.Name) + " " + str(req.Fingerprint))
	case "apps":
		parts := []string{str(req.Action), str(req.Name), str(req.Device)}
		if contains(req.Include, "data") {
			parts = append(parts, "with its data")
		}
		return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
	case "backups":
		on := ""
		if req.On != nil {
			on = strconv.FormatBool(*req.On)
		}
		return strings.Join(strings.Fields(str(req.Action)+" "+str(req.Name)+" "+on), " ")
	case "pictures", "model":
		return strings.Join(strings.Fields(str(req.Action)+" "+str(req.Device)+" "+str(req.Name)), " ")
	case "diagnostics":
		parts := []string{str(req.Action), str(req.Name), str(req.Device)}
		if len(req.Include) > 0 {
			parts = append(parts, "with "+strings.Join(req.Include, " "))
		}
		return strings.TrimSpace(strings.Join(strings.Fields(strings.Join(parts, " ")), " "))
	case "display-set":
		if str(req.Action) == "forget" {
			return str(req.Output) + " forget"
		}
		refresh, scale := 0, 0.0
		if req.Refresh != nil {
			refresh = *req.Refresh
		}
		if req.Scale != nil {
			scale = *req.Scale
		}
		return fmt.Sprintf("%s %s@%d scale %g %s", str(req.Output), str(req.Size), refresh, scale,
			str(req.Transform))
	case "region-set":
		return strings.TrimSpace(str(req.Region) + " " + str(req.Subdivision))
	case "language-set":
		return str(req.Locale)
	case "internet-set":
		on := ""
		if req.On != nil {
			on = strconv.FormatBool(*req.On)
		}
		return strings.TrimSpace(str(req.Action) + " " + str(req.Name) + " " + on)
	case "first-admin", "admin-recover":
		// The username only: the password and the setup code are never written down.
		return str(req.Username)
	}
	return ""
}
