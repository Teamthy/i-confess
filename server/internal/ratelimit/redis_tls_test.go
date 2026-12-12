package ratelimit

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

// TestRedisStoreTLS checks that REDIS_TLS reaches the wire: the store
// completes a TLS handshake, verifies the server certificate, and speaks
// RESP (AUTH, then PING) inside it. A plaintext store against the same
// listener must fail, which is what a managed Redis does to plaintext.
func TestRedisStoreTLS(t *testing.T) {
	cert, pool := selfSigned(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan string, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					// Each command is an array: *N, then $len/value pairs.
					head, err := r.ReadString('\n')
					if err != nil {
						return
					}
					n := 0
					for _, ch := range strings.TrimSpace(head[1:]) {
						n = n*10 + int(ch-'0')
					}
					var parts []string
					for i := 0; i < n; i++ {
						_, _ = r.ReadString('\n')
						v, _ := r.ReadString('\n')
						parts = append(parts, strings.TrimSpace(v))
					}
					got <- strings.Join(parts, " ")
					if len(parts) > 0 && parts[0] == "PING" {
						_, _ = c.Write([]byte("+PONG\r\n"))
					} else {
						_, _ = c.Write([]byte("+OK\r\n"))
					}
				}
			}(c)
		}
	}()

	s := NewRedisStore(ln.Addr().String(), "secret")
	s.TLS = &tls.Config{RootCAs: pool, ServerName: "localhost", MinVersion: tls.VersionTLS12}
	defer s.Close()
	if err := s.Ping(); err != nil {
		t.Fatalf("ping over TLS: %v", err)
	}
	if a, p := <-got, <-got; a != "AUTH secret" || p != "PING" {
		t.Fatalf("commands = %q, %q", a, p)
	}

	plain := NewRedisStore(ln.Addr().String(), "")
	plain.Timeout = 500 * time.Millisecond
	defer plain.Close()
	if err := plain.Ping(); err == nil {
		t.Fatal("plaintext ping to a TLS listener succeeded")
	}

	wrong := NewRedisStore(ln.Addr().String(), "")
	wrong.TLS = &tls.Config{ServerName: "localhost", MinVersion: tls.VersionTLS12} // system roots
	defer wrong.Close()
	if err := wrong.Ping(); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
}

func selfSigned(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		DNSNames:     []string{"localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}
