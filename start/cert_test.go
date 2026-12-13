package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"encoding/xml"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testCert makes a certificate, a CA's when ca, in PEM, and its DER.
func testCert(t *testing.T, name string, ca bool) (string, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
		IsCA:                  ca,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), der
}

func certConfig(file string) string {
	return goodConfig + "certificate:\n  title: marina root CA\n  description: The root the cluster's sites chain to\n  file: " + file + "\n"
}

func get(t *testing.T, h http.Handler, path string) *http.Response {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Result()
}

func TestCertificateDownloads(t *testing.T) {
	dir := t.TempDir()
	certPEM, der := testCert(t, "Holos Private CA <marina>", true)
	file := filepath.Join(dir, "ca.crt")
	writeFile(t, file, certPEM)
	s, _, _ := newTestSite(t, certConfig(file))
	h := s.Handler()

	res := get(t, h, CertificatePath)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != certificateType {
		t.Fatalf("%s: %d %s, want 200 %s", CertificatePath, res.StatusCode, res.Header.Get("Content-Type"), certificateType)
	}
	if string(body) != certPEM {
		t.Errorf("%s is not the certificate:\n%s", CertificatePath, body)
	}
	if cd := res.Header.Get("Content-Disposition"); cd != `attachment; filename="marina-root-ca.crt"` {
		t.Errorf("Content-Disposition %q", cd)
	}

	res = get(t, h, ProfilePath)
	body, _ = io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != profileType {
		t.Fatalf("%s: %d %s, want 200 %s", ProfilePath, res.StatusCode, res.Header.Get("Content-Type"), profileType)
	}
	// Well-formed XML, holding the certificate's DER and its name escaped.
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	for {
		if _, err := dec.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("profile is not XML: %v\n%s", err, body)
		}
	}
	for _, want := range []string{
		"<data>" + base64.StdEncoding.EncodeToString(der) + "</data>",
		"<string>com.apple.security.root</string>",
		"<string>Holos Private CA &lt;marina&gt;</string>",
		"<string>marina root CA</string>",
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("profile does not hold %q:\n%s", want, body)
		}
	}
	// The same certificates make the same profile, so a reinstall replaces.
	if again, _ := io.ReadAll(get(t, h, ProfilePath).Body); !bytes.Equal(again, body) {
		t.Error("the profile changed between two requests")
	}

	page := string(s.Page())
	for _, want := range []string{`<h2 id="certificate">Certificate</h2>`, `href="ca.mobileconfig"`, `href="ca.crt"`, "Certificate Trust Settings", "marina root CA"} {
		if !strings.Contains(page, want) {
			t.Errorf("page does not hold %q", want)
		}
	}

	// A new root in the file is served at the next reload.
	newPEM, _ := testCert(t, "Holos Private CA 2", true)
	writeFile(t, file, newPEM)
	if !s.Reload() {
		t.Fatal("Reload after the certificate changed: false")
	}
	if b, _ := io.ReadAll(get(t, h, CertificatePath).Body); string(b) != newPEM {
		t.Error("the new certificate is not served")
	}
}

func TestCertificateRefused(t *testing.T) {
	dir := t.TempDir()
	leaf, _ := testCert(t, "leaf", false)
	ca, _ := testCert(t, "ca", true)
	for name, content := range map[string]string{
		"not a CA": leaf,
		"a key":    ca + "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n",
		"empty":    "",
		"garbage":  ca + "garbage\n",
	} {
		file := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".crt")
		writeFile(t, file, content)
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".yaml")
		writeFile(t, path, certConfig(file))
		if _, err := NewSite(path, "test", testLogger(&bytes.Buffer{})); err == nil {
			t.Errorf("%s: NewSite: no error", name)
		}
	}
	if _, err := ParseConfig([]byte("cluster: marina\ncertificate:\n  file: relative.crt\n")); err == nil ||
		!strings.Contains(err.Error(), "certificate: title: required") || !strings.Contains(err.Error(), "absolute path") {
		t.Errorf("ParseConfig of a bad certificate: %v", err)
	}
}

func TestNoCertificate(t *testing.T) {
	s, _, _ := newTestSite(t, goodConfig)
	for _, p := range []string{CertificatePath, ProfilePath} {
		if res := get(t, s.Handler(), p); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s with no certificate: %d, want 404", p, res.StatusCode)
		}
	}
	if strings.Contains(string(s.Page()), "Certificate") {
		t.Error("page has a certificate section with no certificate")
	}
}
