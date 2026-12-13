package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"os"
	"strings"
)

// The certificate downloads (Config.Certificate): the root in PEM, as
// application/x-x509-ca-cert, which a browser hands to the system's
// certificate installer, and an Apple configuration profile holding it,
// which Safari on iPhone and iPad offers to install from Settings.
const (
	CertificatePath = "/ca.crt"
	ProfilePath     = "/ca.mobileconfig"

	certificateType = "application/x-x509-ca-cert"
	profileType     = "application/x-apple-aspen-config"
)

// certFiles are the downloads made from the certificate file.
type certFiles struct {
	// pem is every certificate of the file, in PEM, and nothing else.
	pem []byte
	// profile is the configuration profile.
	profile []byte
	// name is the file name the downloads are saved as, without its
	// extension.
	name string
}

// loadCertificate reads c.Certificate's file: one or more PEM
// certificates, each a CA's. Anything else in the file, such as a key, is
// refused.
func loadCertificate(c *Config) (*certFiles, error) {
	if c.Certificate == nil {
		return nil, nil
	}
	data, err := os.ReadFile(c.Certificate.File)
	if err != nil {
		return nil, fmt.Errorf("certificate: %w", err)
	}
	var certs []*x509.Certificate
	var out bytes.Buffer
	for rest := data; ; {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			if len(bytes.TrimSpace(rest)) != 0 {
				return nil, fmt.Errorf("certificate: %s holds something that is not PEM", c.Certificate.File)
			}
			break
		}
		if b.Type != "CERTIFICATE" {
			return nil, fmt.Errorf("certificate: %s holds a %s, not only certificates", c.Certificate.File, b.Type)
		}
		cert, err := x509.ParseCertificate(b.Bytes)
		if err != nil {
			return nil, fmt.Errorf("certificate: %s: %w", c.Certificate.File, err)
		}
		if !cert.IsCA {
			return nil, fmt.Errorf("certificate: %s: %q is not a CA certificate", c.Certificate.File, cert.Subject.CommonName)
		}
		certs = append(certs, cert)
		_ = pem.Encode(&out, &pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
	}
	if len(certs) == 0 {
		return nil, fmt.Errorf("certificate: %s holds no certificate", c.Certificate.File)
	}
	name := fileName(c.Cluster) + "-root-ca"
	return &certFiles{pem: out.Bytes(), profile: profile(c, certs), name: name}, nil
}

// fileName is s with every character but a letter, a digit, a dot or a dash
// made a dash, for a download's file name.
func fileName(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			return r
		}
		return '-'
	}, s)
}

// uuidOf is a UUID made from a hash of the parts, so the profile is the
// same for the same certificates and a second install replaces the first.
func uuidOf(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	b := sum[:16]
	b[6] = b[6]&0x0f | 0x50
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%X-%X-%X-%X-%X", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// profile is an unsigned Apple configuration profile with one
// com.apple.security.root payload for each certificate. Installing it adds
// the roots; iOS trusts one for TLS only once it is turned on under
// Settings, General, About, Certificate Trust Settings.
func profile(c *Config, certs []*x509.Certificate) []byte {
	id := "run.holos.start." + fileName(c.Cluster) + ".root-ca"
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
<key>PayloadContent</key>
<array>
`)
	for i, cert := range certs {
		fp := sha256.Sum256(cert.Raw)
		pid := fmt.Sprintf("%s.%d", id, i+1)
		fmt.Fprintf(&b, `<dict>
<key>PayloadCertificateFileName</key>
<string>%s</string>
<key>PayloadContent</key>
<data>%s</data>
<key>PayloadDescription</key>
<string>Adds a root certificate</string>
<key>PayloadDisplayName</key>
<string>%s</string>
<key>PayloadIdentifier</key>
<string>%s</string>
<key>PayloadType</key>
<string>com.apple.security.root</string>
<key>PayloadUUID</key>
<string>%s</string>
<key>PayloadVersion</key>
<integer>1</integer>
</dict>
`, xmlEscape(fileName(c.Cluster)+"-root-ca-"+fmt.Sprint(i+1)+".cer"),
			base64.StdEncoding.EncodeToString(cert.Raw),
			xmlEscape(cert.Subject.CommonName),
			xmlEscape(pid),
			uuidOf(pid, string(fp[:])))
	}
	fmt.Fprintf(&b, `</array>
<key>PayloadDescription</key>
<string>%s</string>
<key>PayloadDisplayName</key>
<string>%s</string>
<key>PayloadIdentifier</key>
<string>%s</string>
<key>PayloadRemovalDisallowed</key>
<false/>
<key>PayloadType</key>
<string>Configuration</string>
<key>PayloadUUID</key>
<string>%s</string>
<key>PayloadVersion</key>
<integer>1</integer>
</dict>
</plist>
`, xmlEscape("The root certificate of "+c.Cluster+", which its sites' certificates are issued from."),
		xmlEscape(c.Certificate.Title),
		xmlEscape(id),
		uuidOf(id, string(bytes.Join(func() [][]byte {
			var r [][]byte
			for _, c := range certs {
				r = append(r, c.Raw)
			}
			return r
		}(), nil))))
	return b.Bytes()
}

func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
