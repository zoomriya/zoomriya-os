package main

// Apps of pages only (design §6.9, General Settings): no service, just the pages the
// gateway serves from /opt/zoomriya/<id>. A release keeps its pages.tar; the
// one running is unpacked beside the folder and swapped in, so a page never
// mixes two releases.

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// The most a release's pages may unpack to, and how many files.
const (
	maxPagesBytes = 2 << 30
	maxPagesFiles = 50000
)

// publishPages puts release version's pages in place.
func (a *Agent) publishPages(id, version string) error {
	f, err := os.Open(a.path(filepath.Join(appsDir, id, version, "pages.tar")))
	if err != nil {
		return err
	}
	defer f.Close()
	target := a.path(filepath.Join(appPagesRoot, id))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	staging := filepath.Join(filepath.Dir(target), "."+id+".new")
	_ = os.RemoveAll(staging)
	defer os.RemoveAll(staging)
	if err := unpackPages(f, staging); err != nil {
		return refuse("Its pages couldn't be put in place: %s.", err.Error())
	}
	if _, err := os.Stat(filepath.Join(staging, "index.html")); err != nil {
		return refuse("Its pages have no index.html.")
	}
	old := filepath.Join(filepath.Dir(target), "."+id+".old")
	_ = os.RemoveAll(old)
	if err := os.Rename(target, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(staging, target); err != nil {
		_ = os.Rename(old, target)
		return err
	}
	return os.RemoveAll(old)
}

// readableByAll: the gateway's account reads them, whatever the umask was.
func readableByAll(dir string) error {
	return filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if d.IsDir() {
			mode = 0o755
		}
		return os.Chmod(p, mode)
	})
}

// unpackPages writes the tar's folders and plain files under dir, readable
// by all and writable by root only. Anything else (links, devices, a name
// leaving dir) fails it.
func unpackPages(r io.Reader, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	t := tar.NewReader(r)
	var total int64
	for files := 0; ; files++ {
		h, err := t.Next()
		if err == io.EOF {
			return readableByAll(dir)
		}
		if err != nil {
			return fmt.Errorf("the pages are damaged")
		}
		name := path.Clean(strings.TrimPrefix(h.Name, "./"))
		if name == "." {
			continue
		}
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || files >= maxPagesFiles {
			return fmt.Errorf("%q isn't one of its pages", h.Name)
		}
		out := filepath.Join(dir, filepath.FromSlash(name))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(out, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			total += h.Size
			if total > maxPagesBytes {
				return fmt.Errorf("the pages are too big")
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			w, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			_, err = io.Copy(w, io.LimitReader(t, h.Size))
			if cerr := w.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("%q isn't a plain file", h.Name)
		}
	}
}
