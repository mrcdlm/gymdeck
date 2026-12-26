// proxy stellt für die Browser-Tests HTTPS vor gymdeck, wie im Betrieb der NetBird Proxy.
// Nötig, weil das Sitzungs-Cookie nur über HTTPS gilt. Dazu startet er einen nachgebauten OIDC-Anbieter.
//
//	proxy <Adresse> <Ziel> <Adresse des Anbieters> <Zertifikatsdatei>
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"

	"github.com/mrcdlm/gymdeck/internal/fakeidp"
)

func main() {
	target, err := url.Parse(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		log.Fatal(err)
	}
	certificate := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	// gymdeck soll dem Anbieter vertrauen, siehe SSL_CERT_FILE in start-server.sh.
	if err := os.WriteFile(os.Args[4], pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		log.Fatal(err)
	}
	idp, err := fakeidp.New("https://"+os.Args[3], "gymdeck", "erfunden", "sub-erika")
	if err != nil {
		log.Fatal(err)
	}
	go func() { log.Fatal(serve(os.Args[3], idp, certificate)) }()

	log.Fatal(serve(os.Args[1], &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.SetXForwarded()
		r.Out.Host = r.In.Host
	}}, certificate))
}

func serve(addr string, h http.Handler, certificate tls.Certificate) error {
	srv := &http.Server{
		Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}},
	}
	return srv.ListenAndServeTLS("", "")
}
