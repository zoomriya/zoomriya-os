package main

// The signing key's file (design §6.9, OS-22): locked with a password, and
// short enough to write on paper. The same text is the file, the copy on a
// USB stick and the copy on paper:
//
//	# comments: the key's name and its public line for app-keys
//	ZAPP-KEY-1
//	ABCD EFGH IJKL ...   (base32 in groups of four)
//
// The groups hold salt (16 bytes), nonce (12) and the sealed Ed25519 seed (32
// plus a 16-byte tag): 76 bytes, 122 characters. The seed is sealed with
// AES-256-GCM under a key from PBKDF2-SHA256 of the password.

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

const (
	keyMagic       = "ZAPP-KEY-1"
	keyIterations  = 600_000
	keySaltBytes   = 16
	keyNonceBytes  = 12
	minPasswordLen = 12
)

var keyEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// errWrongPassword covers a mistyped password and a key typed wrong from
// paper: the seal can't tell them apart.
var errWrongPassword = errors.New("wrong password, or the key was typed wrong")

func passwordKey(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, keyIterations, 32)
}

func keyAEAD(password string, salt []byte) (cipher.AEAD, error) {
	k, err := passwordKey(password, salt)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// lockKey seals priv's seed with password and returns the file's text.
func lockKey(name string, priv ed25519.PrivateKey, password string) (string, error) {
	salt := make([]byte, keySaltBytes)
	nonce := make([]byte, keyNonceBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	aead, err := keyAEAD(password, salt)
	if err != nil {
		return "", err
	}
	raw := append(append(salt, nonce...), aead.Seal(nil, nonce, priv.Seed(), []byte(keyMagic))...)
	pub := priv.Public().(ed25519.PublicKey)

	var b strings.Builder
	fmt.Fprintf(&b, "# ZOOMRIYA app signing key %q, locked with a password.\n", name)
	fmt.Fprintf(&b, "# Its line in zoomriya-base's app-keys: %s\n", appKeysLine(pub, name))
	b.WriteString("# Keep copies off the release computer: one on a USB stick, one on paper.\n")
	b.WriteString("# On paper, the lines below are enough.\n")
	b.WriteString(keyMagic + "\n")
	b.WriteString(groups(keyEncoding.EncodeToString(raw)))
	return b.String(), nil
}

// groups splits s into groups of four, eight to a line.
func groups(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i += 4 {
		b.WriteString(s[i:min(i+4, len(s))])
		switch {
		case i+4 >= len(s):
			b.WriteString("\n")
		case (i/4)%8 == 7:
			b.WriteString("\n")
		default:
			b.WriteString(" ")
		}
	}
	return b.String()
}

func appKeysLine(pub ed25519.PublicKey, name string) string {
	return fmt.Sprintf("ed25519 %s %s", base64.StdEncoding.EncodeToString(pub), name)
}

// keyBody is the file's text without comments and blank lines.
func keyBody(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}

// isLocked tells a locked key from an older unlocked one (one base64 line).
func isLocked(text string) bool {
	body := keyBody(text)
	return len(body) > 0 && strings.EqualFold(strings.ReplaceAll(body[0], " ", ""), keyMagic)
}

// unlockKey opens a key file's text. typed groups from paper may use
// lowercase, spaces or dashes, and 0, 1 or 8 for O, I or B.
func unlockKey(text, password string) (ed25519.PrivateKey, error) {
	body := keyBody(text)
	if !isLocked(text) {
		return nil, errors.New("not a ZOOMRIYA app key")
	}
	clean := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			r -= 'a' - 'A'
		case r == '0':
			r = 'O'
		case r == '1':
			r = 'I'
		case r == '8':
			r = 'B'
		}
		if (r >= 'A' && r <= 'Z') || (r >= '2' && r <= '7') {
			return r
		}
		return -1
	}, strings.Join(body[1:], ""))
	raw, err := keyEncoding.DecodeString(clean)
	if err != nil || len(raw) != keySaltBytes+keyNonceBytes+ed25519.SeedSize+16 {
		return nil, errors.New("the key isn't complete: a group is missing or extra")
	}
	salt, nonce, sealed := raw[:keySaltBytes], raw[keySaltBytes:keySaltBytes+keyNonceBytes], raw[keySaltBytes+keyNonceBytes:]
	aead, err := keyAEAD(password, salt)
	if err != nil {
		return nil, err
	}
	seed, err := aead.Open(nil, nonce, sealed, []byte(keyMagic))
	if err != nil {
		return nil, errWrongPassword
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// loadKey reads a key file, asking for its password. An older unlocked key
// (one base64 line, as keygen wrote before) still works, with a warning.
func loadKey(path string, in *bufio.Reader) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := string(data)
	if !isLocked(text) {
		body := keyBody(text)
		if len(body) == 1 {
			if raw, err := base64.StdEncoding.DecodeString(body[0]); err == nil && len(raw) == ed25519.PrivateKeySize {
				fmt.Fprintf(os.Stderr, "zapp: %s isn't locked with a password; lock it with: zapp key-lock %s\n", path, path)
				return ed25519.PrivateKey(raw), nil
			}
		}
		return nil, fmt.Errorf("%s isn't a zapp key", path)
	}
	password, err := askPassword(in, "Password for "+path+": ")
	if err != nil {
		return nil, err
	}
	return unlockKey(text, password)
}

// askPassword reads a password without showing it when stdin is a terminal;
// otherwise it reads one line, for scripts and tests.
func askPassword(in *bufio.Reader, prompt string) (string, error) {
	terminal := isTerminal()
	if terminal {
		fmt.Fprint(os.Stderr, prompt)
		_ = stty("-echo")
		defer func() {
			_ = stty("echo")
			fmt.Fprintln(os.Stderr)
		}()
	}
	line, err := in.ReadString('\n')
	if err != nil && !(err == io.EOF && line != "") {
		return "", errors.New("no password given")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// newPassword asks twice and checks the length.
func newPassword(in *bufio.Reader) (string, error) {
	p1, err := askPassword(in, fmt.Sprintf("New password (at least %d characters): ", minPasswordLen))
	if err != nil {
		return "", err
	}
	if len([]rune(p1)) < minPasswordLen {
		return "", fmt.Errorf("the password needs at least %d characters", minPasswordLen)
	}
	p2, err := askPassword(in, "The same password again: ")
	if err != nil {
		return "", err
	}
	if p1 != p2 {
		return "", errors.New("the two passwords aren't the same")
	}
	return p1, nil
}

func isTerminal() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func stty(arg string) error {
	cmd := exec.Command("stty", arg)
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
