package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testPassword = "correct horse battery"

func newTestKey(t *testing.T) (ed25519.PrivateKey, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	text, err := lockKey("release", priv, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	return priv, text
}

func TestLockedKeyOpensWithItsPassword(t *testing.T) {
	priv, text := newTestKey(t)
	got, err := unlockKey(text, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(priv) {
		t.Fatal("unlocked key isn't the one locked")
	}
	if strings.Contains(text, base64.StdEncoding.EncodeToString(priv.Seed())) {
		t.Fatal("the seed is in the file in the clear")
	}
	if !strings.Contains(text, appKeysLine(priv.Public().(ed25519.PublicKey), "release")) {
		t.Fatal("the file doesn't name its app-keys line")
	}
}

func TestWrongPasswordIsRefused(t *testing.T) {
	_, text := newTestKey(t)
	if _, err := unlockKey(text, "not the password"); err != errWrongPassword {
		t.Fatalf("got %v, want %v", err, errWrongPassword)
	}
}

// paper is what someone writes down: the magic line and the groups only.
func paper(text string) string {
	return strings.Join(keyBody(text), "\n")
}

func TestKeyTypedFromPaper(t *testing.T) {
	priv, text := newTestKey(t)
	body := paper(text)
	groupsOnly := body[strings.Index(body, "\n")+1:]

	for name, typed := range map[string]string{
		"as written":     body,
		"lowercase":      strings.ToLower(body),
		"dashes":         keyMagic + "\n" + strings.ReplaceAll(strings.ReplaceAll(groupsOnly, " ", "-"), "\n", "-"),
		"one line":       keyMagic + "\n" + strings.ReplaceAll(groupsOnly, "\n", " "),
		"digits for OIB": keyMagic + "\n" + strings.NewReplacer("O", "0", "I", "1", "B", "8").Replace(groupsOnly),
	} {
		got, err := unlockKey(typed, testPassword)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !got.Equal(priv) {
			t.Errorf("%s: a different key", name)
		}
	}

	if len(strings.Fields(groupsOnly)) != 31 {
		t.Errorf("paper has %d groups, want 31", len(strings.Fields(groupsOnly)))
	}
}

func TestMistypedPaperIsRefused(t *testing.T) {
	_, text := newTestKey(t)
	body := paper(text)
	fields := strings.Fields(body[strings.Index(body, "\n")+1:])

	missing := keyMagic + "\n" + strings.Join(fields[1:], " ")
	if _, err := unlockKey(missing, testPassword); err == nil || err == errWrongPassword {
		t.Errorf("a missing group: got %v", err)
	}

	changed := append([]string{}, fields...)
	if changed[3][0] == 'A' {
		changed[3] = "B" + changed[3][1:]
	} else {
		changed[3] = "A" + changed[3][1:]
	}
	if _, err := unlockKey(keyMagic+"\n"+strings.Join(changed, " "), testPassword); err != errWrongPassword {
		t.Errorf("a changed letter: got %v, want %v", err, errWrongPassword)
	}
}

func TestLoadKey(t *testing.T) {
	dir := t.TempDir()
	priv, text := newTestKey(t)

	locked := filepath.Join(dir, "locked.key")
	if err := os.WriteFile(locked, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadKey(locked, bufio.NewReader(strings.NewReader(testPassword+"\n")))
	if err != nil || !got.Equal(priv) {
		t.Fatalf("locked: %v", err)
	}

	// An older key, one base64 line, still signs.
	old := filepath.Join(dir, "old.key")
	if err := os.WriteFile(old, []byte(base64.StdEncoding.EncodeToString(priv)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = loadKey(old, bufio.NewReader(strings.NewReader("")))
	if err != nil || !got.Equal(priv) {
		t.Fatalf("old: %v", err)
	}

	junk := filepath.Join(dir, "junk.key")
	if err := os.WriteFile(junk, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadKey(junk, bufio.NewReader(strings.NewReader(testPassword+"\n"))); err == nil {
		t.Fatal("junk was taken as a key")
	}
}

func TestNewPassword(t *testing.T) {
	for input, ok := range map[string]bool{
		testPassword + "\n" + testPassword + "\n": true,
		"short\nshort\n": false,
		testPassword + "\n" + testPassword + "x\n": false,
		"": false,
	} {
		_, err := newPassword(bufio.NewReader(strings.NewReader(input)))
		if (err == nil) != ok {
			t.Errorf("%q: got %v", input, err)
		}
	}
}
