// zapp makes ZOOMRIYA app packages (design §6.9), for zoomriya-apps' release
// builds. It isn't installed on the box.
//
//	zapp keygen NAME
//	    NAME.key: the private key, locked with a password asked twice (see
//	    key.go); prints the line for zoomriya-base's app-keys. Keep copies
//	    off the release computer: on a USB stick and on paper.
//	zapp key-check NAME.key
//	    asks the password and prints the key's app-keys line: after copying
//	    the key back, or typing it in from paper, to see it's the right one.
//	zapp key-lock NAME.key
//	    locks an older unlocked key, or changes a locked key's password.
//	zapp pack -key NAME.key -manifest app.json -image image.tar -o photos-1.4.2.zapp units/*.service
//	    app.json: id, name, version, publisher, description, min_os, image
//	    ("image.tar"), start, migrate, data, databases. Files and units are
//	    filled in from the files given.
//	zapp verify -keys app-keys PACKAGE
//	    checks a package as the box would, and prints its manifest.
package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"zoomriya.com/os/zoomriya-agent/zapp"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "keygen":
		err = keygen(os.Args[2:])
	case "key-check":
		err = keyCheck(os.Args[2:])
	case "key-lock":
		err = keyLock(os.Args[2:])
	case "pack":
		err = pack(os.Args[2:])
	case "verify":
		err = verify(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "zapp:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: zapp keygen NAME | key-check KEY | key-lock KEY | pack -key K -manifest M (-image I | -pages P) [-with APP.zapp]... [-o OUT] UNITS... | verify -keys F PACKAGE")
	os.Exit(2)
}

func keygen(args []string) error {
	if len(args) != 1 {
		usage()
	}
	path, name := args[0]+".key", filepath.Base(args[0])
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s is already there; it isn't replaced", path)
	}
	password, err := newPassword(bufio.NewReader(os.Stdin))
	if err != nil {
		return err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	if err := writeKey(path, name, priv, password, false); err != nil {
		return err
	}
	fmt.Println(appKeysLine(pub, name))
	fmt.Fprintf(os.Stderr, "zapp: %s written. Copy it to a USB stick and onto paper now.\n", path)
	return nil
}

// writeKey writes a locked key file, replacing path only when asked.
func writeKey(path, name string, priv ed25519.PrivateKey, password string, replace bool) error {
	text, err := lockKey(name, priv, password)
	if err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	target := path
	if replace {
		target = path + ".new"
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(target, flags, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if replace {
		return os.Rename(target, path)
	}
	return nil
}

func keyName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".key")
}

func keyCheck(args []string) error {
	if len(args) != 1 {
		usage()
	}
	priv, err := loadKey(args[0], bufio.NewReader(os.Stdin))
	if err != nil {
		return err
	}
	fmt.Println(appKeysLine(priv.Public().(ed25519.PublicKey), keyName(args[0])))
	return nil
}

func keyLock(args []string) error {
	if len(args) != 1 {
		usage()
	}
	in := bufio.NewReader(os.Stdin)
	priv, err := loadKey(args[0], in)
	if err != nil {
		return err
	}
	password, err := newPassword(in)
	if err != nil {
		return err
	}
	if err := writeKey(args[0], keyName(args[0]), priv, password, true); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "zapp: %s locked. Replace the copies on the USB stick and on paper.\n", args[0])
	return nil
}

func pack(args []string) error {
	fs := flag.NewFlagSet("pack", flag.ExitOnError)
	keyFile := fs.String("key", "", "the private key")
	manifestFile := fs.String("manifest", "", "the app's manifest")
	image := fs.String("image", "", "the image tar")
	pages := fs.String("pages", "", "the pages' tar, for an app of pages only")
	var with listFlag
	fs.Var(&with, "with", "the package of an app it comes with, <id>-<version>.zapp (again for more)")
	out := fs.String("o", "", "the package to write")
	_ = fs.Parse(args)
	if *keyFile == "" || *manifestFile == "" || (*image == "") == (*pages == "") {
		usage()
	}
	priv, err := loadKey(*keyFile, bufio.NewReader(os.Stdin))
	if err != nil {
		return err
	}
	data, err := os.ReadFile(*manifestFile)
	if err != nil {
		return err
	}
	var m zapp.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	if *out == "" {
		*out = m.ID + "-" + m.Version + ".zapp"
	}
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	if *pages != "" {
		m.Pages, m.Image = "pages.tar", ""
	}
	src := zapp.Sources{Image: *image, Pages: *pages, Units: fs.Args(), With: with}
	if err := zapp.PackSources(f, m, priv, src); err != nil {
		f.Close()
		os.Remove(*out)
		return err
	}
	fmt.Println(*out)
	return f.Close()
}

// listFlag is a flag given more than once.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func verify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	keysFile := fs.String("keys", "", "trusted keys, as in zoomriya-base's app-keys")
	_ = fs.Parse(args)
	if *keysFile == "" || fs.NArg() != 1 {
		usage()
	}
	keys, err := os.ReadFile(*keysFile)
	if err != nil {
		return err
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer f.Close()
	dir, err := os.MkdirTemp("", "zapp-verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	m, err := zapp.Extract(f, zapp.ParseKeys(string(keys)), dir)
	if err != nil {
		return err
	}
	out, _ := json.MarshalIndent(m, "", "  ")
	fmt.Println(string(out))
	return nil
}
