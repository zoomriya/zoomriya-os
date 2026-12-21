package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// bundle writes a certificate, and its key, for these names, as the agent
// and connectd write them.
func bundle(t *testing.T, path string, names []string, ips []net.IP, notAfter time.Time) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: names[0]},
		DNSNames: names, IPAddresses: ips, NotBefore: time.Now().Add(-time.Hour), NotAfter: notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalECPrivateKey(key)
	out := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	out = append(out, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})...)
	if err := os.WriteFile(path, out, 0o640); err != nil {
		t.Fatal(err)
	}
}

func TestCertificatesByName(t *testing.T) {
	dir := t.TempDir()
	year := time.Now().Add(365 * 24 * time.Hour)
	bundle(t, filepath.Join(dir, "box.pem"), []string{"maplehouse.local"}, []net.IP{net.ParseIP("192.168.1.10")}, year)
	bundle(t, filepath.Join(dir, "connect.pem"), []string{"maplehouse.zoomriya.app"}, nil, year)
	bundle(t, filepath.Join(dir, "old.pem"), []string{"old.zoomriya.app"}, nil, time.Now().Add(-time.Minute))
	c := NewCertificates(dir)

	for name, want := range map[string]string{
		"maplehouse.zoomriya.app": "maplehouse.zoomriya.app",
		"maplehouse.local":        "maplehouse.local",
		"unknown.example":         "maplehouse.local", // the box's own answers the rest
	} {
		cert, err := c.Get(&tls.ClientHelloInfo{ServerName: name})
		if err != nil || cert.Leaf.DNSNames[0] != want {
			t.Errorf("%s: %v %v", name, err, cert)
		}
	}
	for host, want := range map[string]bool{
		"maplehouse.zoomriya.app": true, "MapleHouse.local": true, "192.168.1.10": true,
		"old.zoomriya.app": false, "evil.example": false,
	} {
		if c.Names(host) != want {
			t.Errorf("Names(%s) = %v", host, !want)
		}
	}
}

// The box's certificate authority is public: a paired laptop takes it through
// connectd, to trust the box (zoomriya-connect laptop/src/trust.rs).
func TestTheAuthorityIsServed(t *testing.T) {
	b := newBox(t)
	b.atLaptop()
	if w, _ := b.do("GET", "/zoomriya-box.crt", nil); w.Code != http.StatusNotFound {
		t.Fatalf("none yet: %d", w.Code)
	}
	b.srv.Cfg.CAFile = filepath.Join(t.TempDir(), "ca.crt")
	os.WriteFile(b.srv.Cfg.CAFile, []byte("-----BEGIN CERTIFICATE-----\n"), 0o644)
	for _, side := range []func(){b.atLaptop, b.atHome} {
		side()
		w, _ := b.do("GET", "/zoomriya-box.crt", nil)
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/x-x509-ca-cert" || !strings.HasPrefix(w.Body.String(), "-----BEGIN") {
			t.Fatalf("served: %d %q", w.Code, w.Header().Get("Content-Type"))
		}
	}
}
