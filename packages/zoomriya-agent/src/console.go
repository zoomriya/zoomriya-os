// The console on the box's own screen (design §7.1): a text sign-in on tty2,
// as `admin` with sudo, for an admin standing at the box with a keyboard,
// such as when the network or Box Desktop is broken. Off by default; an
// admin turns it on in Box Desktop with a console password of its own, and
// it stays on until an admin turns it off. Nothing about it reaches the
// network: sshd stays key-only, so the password works at the box only.
//
// The password's hash is kept under /data with its state, so restoring the
// OS doesn't undo it; each start puts admin's password and tty2's sign-in
// back as the state says (ssh-apply). Reset the system and Erase everything
// turn it off.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	consoleDir   = "data/zoomriya-os/console"
	consoleState = consoleDir + "/on.json"
	consoleTTY   = "tty2"
	consoleGetty = "getty@" + consoleTTY + ".service"
	// What admin's password is while the console is off: no password at all,
	// as systemd-sysusers made the account.
	lockedPassword = "!*"
	// A prototype's test image keeps its own sign-in on tty2 (model-faster.md
	// §8.3), so turning the console off leaves it running there.
	testBuildMark = "etc/zoomriya/test-build"
)

type consoleOn struct {
	Since string `json:"since"`
	By    string `json:"by"`
	// Hash: admin's password as /etc/shadow keeps it, put back at each start.
	Hash string `json:"hash"`
}

func (a *Agent) consoleIsOn() *consoleOn {
	data, err := os.ReadFile(a.path(consoleState))
	if err != nil {
		return nil
	}
	var on consoleOn
	if json.Unmarshal(data, &on) != nil || !strings.HasPrefix(on.Hash, "$") {
		return nil
	}
	return &on
}

// consoleTurnOn sets admin's password and opens tty2's sign-in. Turning it
// on again while it is on changes the password.
func (a *Agent) consoleTurnOn(req Request) (Response, error) {
	password := ""
	if req.Password != nil {
		password = *req.Password
	}
	if n := utf8.RuneCountInString(password); n < minPassword || n > 256 || strings.ContainsAny(password, "\r\n:") {
		return nil, refuse("The console password must be %d to 256 characters, without a colon.", minPassword)
	}
	runInput := a.RunInput
	if runInput == nil {
		runInput = runWithInput
	}
	// On standard input, so the password never shows in the list of processes.
	if _, err := runInput(accessUser+":"+password+"\n", "chpasswd"); err != nil {
		return nil, err
	}
	hash, err := a.shadowHash()
	if err != nil {
		_, _ = runInput(accessUser+":"+lockedPassword+"\n", "chpasswd", "-e")
		return nil, err
	}
	on := consoleOn{Since: a.now().UTC().Format(time.RFC3339), By: req.By, Hash: hash}
	wasOn := a.consoleIsOn()
	if wasOn != nil {
		on.Since, on.By = wasOn.Since, wasOn.By
	}
	data, _ := json.Marshal(on)
	if err := writeFileAtomic(a.path(consoleState), data, 0o600); err != nil {
		_ = a.consoleClose()
		return nil, err
	}
	if _, err := a.Run("systemctl", "start", consoleGetty); err != nil {
		_ = os.Remove(a.path(consoleState))
		_ = a.consoleClose()
		return nil, err
	}
	if wasOn == nil {
		a.notify("access", "warning", fmt.Sprintf("The console on the box's screen was turned on by %s. "+
			"Anyone at the box with its password can sign in.", req.By))
	} else {
		a.notify("access", "info", fmt.Sprintf("The console's password was changed by %s.", req.By))
	}
	return a.accessStatus(), nil
}

func (a *Agent) consoleTurnOff(req Request) (Response, error) {
	wasOn := a.consoleIsOn() != nil
	if err := os.Remove(a.path(consoleState)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := a.consoleClose(); err != nil {
		return nil, err
	}
	if wasOn {
		a.notify("access", "info", fmt.Sprintf("The console on the box's screen was turned off by %s.", req.By))
	}
	return a.accessStatus(), nil
}

// shadowHash: admin's password hash, as chpasswd just wrote it.
func (a *Agent) shadowHash() (string, error) {
	out, err := a.Run("getent", "shadow", accessUser)
	if err != nil {
		return "", err
	}
	fields := strings.Split(strings.TrimSpace(string(out)), ":")
	if len(fields) < 2 || !strings.HasPrefix(fields[1], "$") {
		return "", errors.New("admin's password wasn't set")
	}
	return fields[1], nil
}

// consoleOpen: admin's password from the kept hash, and tty2's sign-in.
func (a *Agent) consoleOpen(on *consoleOn) error {
	runInput := a.RunInput
	if runInput == nil {
		runInput = runWithInput
	}
	if _, err := runInput(accessUser+":"+on.Hash+"\n", "chpasswd", "-e"); err != nil {
		return err
	}
	_, err := a.Run("systemctl", "start", consoleGetty)
	return err
}

// consoleClose: admin without a password, tty2's sign-in stopped (but for a
// test image's own) and admin's sessions there ended; each step tried even
// when one before it fails. SSH's sessions, by key, are advanced access's.
func (a *Agent) consoleClose() error {
	runInput := a.RunInput
	if runInput == nil {
		runInput = runWithInput
	}
	_, first := runInput(accessUser+":"+lockedPassword+"\n", "chpasswd", "-e")
	if _, err := os.Stat(a.path(testBuildMark)); err != nil {
		if _, err := a.Run("systemctl", "stop", consoleGetty); err != nil && first == nil {
			first = err
		}
	}
	for _, id := range a.consoleSessions() {
		_, _ = a.Run("loginctl", "terminate-session", id)
	}
	return first
}

// consoleSessions: admin's sessions on tty2, from logind.
func (a *Agent) consoleSessions() []string {
	out, err := a.Run("loginctl", "list-sessions", "--output=json")
	if err != nil {
		return nil
	}
	var sessions []struct {
		Session string `json:"session"`
		User    string `json:"user"`
		TTY     string `json:"tty"`
	}
	if json.Unmarshal(out, &sessions) != nil {
		return nil
	}
	ids := []string{}
	for _, s := range sessions {
		if s.User == accessUser && s.TTY == consoleTTY {
			ids = append(ids, s.Session)
		}
	}
	return ids
}

// consoleApply puts the console as its state says, at each start.
func (a *Agent) consoleApply() error {
	if on := a.consoleIsOn(); on != nil {
		return a.consoleOpen(on)
	}
	return a.consoleClose()
}

// consoleReset: Reset the system and Erase everything leave the console off.
func (a *Agent) consoleReset() error {
	if err := os.RemoveAll(a.path(consoleDir)); err != nil {
		return err
	}
	return a.consoleClose()
}
