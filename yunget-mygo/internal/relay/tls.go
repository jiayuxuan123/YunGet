package relay

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TLSIdentity holds the persistent self-signed ECDSA P-256 certificate used to encrypt
// LAN cross-device relay traffic and its uppercase colonless SHA-256 fingerprint for pinning.
type TLSIdentity struct {
	Certificate tls.Certificate
	Fingerprint string // 64-char lowercase hex SHA-256 of leaf DER certificate
}

// LoadOrCreateTLSIdentity loads a persistent ECDSA P-256 certificate from dataDir (or creates
// an ephemeral one in memory when dataDir == "") with SANs covering localhost and current LAN IPs.
func LoadOrCreateTLSIdentity(dataDir string) (*TLSIdentity, error) {
	var certPath, keyPath string
	if strings.TrimSpace(dataDir) != "" {
		certPath = filepath.Join(dataDir, "relay_tls_cert.pem")
		keyPath = filepath.Join(dataDir, "relay_tls_key.pem")
		if id, err := loadTLSIdentityFromFiles(certPath, keyPath); err == nil {
			return id, nil
		}
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("relay tls: generate key: %w", err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, fmt.Errorf("relay tls: serial: %w", err)
	}

	ipSANs := collectLocalIPs()
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "YunGet LAN Relay",
			Organization: []string{"YunGet"},
		},
		NotBefore:             time.Now().Add(-5 * time.Minute),
		NotAfter:              time.Now().Add(3 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost", "yunget.local"},
		IPAddresses:           ipSANs,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, fmt.Errorf("relay tls: create cert: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("relay tls: marshal key: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	if certPath != "" && keyPath != "" {
		_ = os.MkdirAll(filepath.Dir(certPath), 0o755)
		_ = os.WriteFile(certPath, certPEM, 0o644)
		_ = os.WriteFile(keyPath, keyPEM, 0o600)
	}

	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(der)
	return &TLSIdentity{
		Certificate: tlsCert,
		Fingerprint: hex.EncodeToString(sum[:]),
	}, nil
}

func loadTLSIdentityFromFiles(certPath, keyPath string) (*TLSIdentity, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(certPEM)
	if block == nil || len(block.Bytes) == 0 {
		return nil, fmt.Errorf("invalid cert pem")
	}
	parsed, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	// Regenerate if expiring within 30 days.
	if time.Now().Add(30 * 24 * time.Hour).After(parsed.NotAfter) {
		return nil, fmt.Errorf("cert expiring soon")
	}
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(block.Bytes)
	return &TLSIdentity{
		Certificate: tlsCert,
		Fingerprint: hex.EncodeToString(sum[:]),
	}, nil
}

func collectLocalIPs() []net.IP {
	seen := map[string]bool{}
	var ips []net.IP
	add := func(ip net.IP) {
		if ip == nil {
			return
		}
		k := ip.String()
		if seen[k] {
			return
		}
		seen[k] = true
		ips = append(ips, ip)
	}
	add(net.ParseIP("127.0.0.1"))
	add(net.ParseIP("::1"))
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				var ip net.IP
				switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				if ip != nil && !ip.IsMulticast() && !ip.IsUnspecified() {
					add(ip)
				}
			}
		}
	}
	return ips
}

// PrimaryLANIP returns the preferred local private IPv4 address for LAN pairing display.
func PrimaryLANIP() string {
	for _, ip := range collectLocalIPs() {
		v4 := ip.To4()
		if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() {
			continue
		}
		if v4.IsPrivate() {
			return v4.String()
		}
	}
	return "127.0.0.1"
}
