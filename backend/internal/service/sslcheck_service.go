package service

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	sslDialTimeout    = 5 * time.Second
	defaultTLSPort    = 443
	expiryWarningDays = 14
)

type SslCheckRequest struct {
	Host string `json:"host"`
	// Port defaults to 443 (HTTPS) when zero — almost every other TLS
	// service (SMTPS, IMAPS, a custom API) still speaks the same protocol
	// on a different port, so this is left open rather than hardcoded.
	Port int `json:"port,omitempty"`
}

// SslCertificateInfo describes one certificate in a chain. Leaf is the
// server's own certificate; everything after it is whoever vouched for it,
// ending in a self-signed root.
type SslCertificateInfo struct {
	Subject            string   `json:"subject"`
	Issuer             string   `json:"issuer"`
	NotBefore          string   `json:"notBefore"`
	NotAfter           string   `json:"notAfter"`
	DaysUntilExpiry    int      `json:"daysUntilExpiry"`
	SerialNumber       string   `json:"serialNumber"`
	SignatureAlgorithm string   `json:"signatureAlgorithm"`
	PublicKeyAlgorithm string   `json:"publicKeyAlgorithm"`
	KeyBits            int      `json:"keyBits,omitempty"`
	Sans               []string `json:"sans,omitempty"`
	IsCA               bool     `json:"isCA"`
	// Fingerprints identify this exact certificate (a hash of its raw DER
	// bytes) — unrelated to SignatureAlgorithm, which is about how the CA
	// signed it. SHA-256 is the one worth trusting; SHA-1 and MD5 are
	// included only because older tooling still displays them for
	// cross-checking against a certificate you already have on hand.
	FingerprintSha256 string `json:"fingerprintSha256"`
	FingerprintSha1   string `json:"fingerprintSha1"`
	FingerprintMd5    string `json:"fingerprintMd5"`
	// Pem is the certificate re-encoded in the standard
	// "-----BEGIN CERTIFICATE-----" text format, so the frontend can offer
	// it as a downloadable file without a separate backend round trip.
	Pem string `json:"pem"`
	// Verified is per-certificate, distinct from the connection-wide
	// ChainTrusted: it answers "was *this specific link* in the chain
	// cryptographically signed by whatever comes after it", regardless of
	// whether the chain as a whole reached a root this system trusts.
	Verified           bool   `json:"verified"`
	VerificationDetail string `json:"verificationDetail"`
}

type SslCheckResult struct {
	Host        string               `json:"host"`
	Port        int                  `json:"port"`
	Protocol    string               `json:"protocol"`
	CipherSuite string               `json:"cipherSuite"`
	Chain       []SslCertificateInfo `json:"chain"`
	// HostnameMatches and ChainTrusted are reported separately because
	// they're independent failure modes: a perfectly valid, CA-signed
	// certificate can still be the wrong certificate for this hostname.
	HostnameMatches bool              `json:"hostnameMatches"`
	ChainTrusted    bool              `json:"chainTrusted"`
	ChainError      string            `json:"chainError,omitempty"`
	IsExpired       bool              `json:"isExpired"`
	IsSelfSigned    bool              `json:"isSelfSigned"`
	Warnings        []SecurityWarning `json:"warnings,omitempty"`
}

// SecurityWarning pairs a short, user-facing finding with the security
// rationale behind flagging it — sourced from published TLS/PKI guidance
// (RFC 8996, NIST SP 800-52, IETF RFC 7465, and documented CVEs like Logjam
// and the 2017 SHA-1 collision) rather than an arbitrary opinion, so the
// "why" is defensible, not just a red label.
type SecurityWarning struct {
	Message string `json:"message"`
	Reason  string `json:"reason"`
}

type SslCheckService struct{}

func NewSslCheckService() *SslCheckService {
	return &SslCheckService{}
}

func (s *SslCheckService) CheckCertificate(ctx context.Context, request SslCheckRequest) (SslCheckResult, error) {
	host, err := validateHost(request.Host)
	if err != nil {
		return SslCheckResult{}, err
	}

	port := request.Port
	if port == 0 {
		port = defaultTLSPort
	}
	if _, err := validatePort(port); err != nil {
		return SslCheckResult{}, err
	}

	dialer := &net.Dialer{Timeout: sslDialTimeout}
	// InsecureSkipVerify disables Go's automatic chain/hostname check at
	// dial time — without it, a dial to an expired or self-signed cert
	// fails outright and we'd never see *why*. Verification is done by hand
	// below instead, once the certificates are actually in front of us.
	conn, err := tls.DialWithDialer(dialer, "tcp", net.JoinHostPort(host, strconv.Itoa(port)), &tls.Config{
		ServerName:         host,
		InsecureSkipVerify: true,
	})
	if err != nil {
		return SslCheckResult{}, subnet.CodeError{Code: "TLS_CONNECTION_FAILED", Err: err}
	}
	defer conn.Close()

	state := conn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return SslCheckResult{}, subnet.CodeError{Code: "TLS_CONNECTION_FAILED", Err: errors.New("server presented no certificate")}
	}
	leaf := state.PeerCertificates[0]

	result := SslCheckResult{
		Host:        host,
		Port:        port,
		Protocol:    tlsVersionName(state.Version),
		CipherSuite: tls.CipherSuiteName(state.CipherSuite),
	}

	result.HostnameMatches = leaf.VerifyHostname(host) == nil
	result.IsSelfSigned = len(state.PeerCertificates) == 1 && leaf.Issuer.String() == leaf.Subject.String()
	result.IsExpired = time.Now().After(leaf.NotAfter) || time.Now().Before(leaf.NotBefore)

	intermediates := x509.NewCertPool()
	for _, cert := range state.PeerCertificates[1:] {
		intermediates.AddCert(cert)
	}

	// Roots is left nil so Go falls back to the OS's own trust store — the
	// same set of CAs a browser on this machine would trust.
	chains, verifyErr := leaf.Verify(x509.VerifyOptions{Intermediates: intermediates})
	if verifyErr == nil && len(chains) > 0 {
		result.ChainTrusted = true
		// chains[0] is the resolved chain including the root CA, even
		// though the server itself never sent it — that root only exists
		// in our local trust store.
		result.Chain = verifiedCertInfoChain(chains[0])
	} else {
		if verifyErr != nil {
			result.ChainError = verifyErr.Error()
		}
		result.Chain = unverifiedCertInfoChain(state.PeerCertificates)
	}

	result.Warnings = buildWarnings(result)

	return result, nil
}

// verifiedCertInfoChain is used once Verify() has already confirmed every
// signature in the chain resolves to a root this system trusts — that check
// covers every link at once, so each certificate here is provably valid.
func verifiedCertInfoChain(certs []*x509.Certificate) []SslCertificateInfo {
	infos := make([]SslCertificateInfo, 0, len(certs))
	for _, cert := range certs {
		info := certInfo(cert)
		info.Verified = true
		info.VerificationDetail = "Signature verified — this certificate is part of a chain that resolves to a root already trusted by this system."
		infos = append(infos, info)
	}
	return infos
}

// unverifiedCertInfoChain runs when the chain didn't resolve to a trusted
// root. Rather than mark every certificate red for the same reason, each
// link's own signature is checked individually against whatever the server
// presented as its issuer — this pinpoints exactly which link is broken
// (or shows that every link is fine and only the root is untrusted).
func unverifiedCertInfoChain(certs []*x509.Certificate) []SslCertificateInfo {
	infos := make([]SslCertificateInfo, 0, len(certs))
	now := time.Now()

	for i, cert := range certs {
		info := certInfo(cert)

		switch {
		case now.Before(cert.NotBefore) || now.After(cert.NotAfter):
			info.VerificationDetail = "Not currently valid — outside this certificate's own validity window."
		case i+1 < len(certs):
			if err := cert.CheckSignatureFrom(certs[i+1]); err == nil {
				info.Verified = true
				info.VerificationDetail = "Signature verified against the next certificate in the chain — this link is fine on its own."
			} else {
				info.VerificationDetail = "Signature does not verify against the certificate presented as its issuer."
			}
		case cert.Issuer.String() == cert.Subject.String():
			// CheckSignatureFrom also enforces CA constraints (IsCA + key
			// usage), not just the raw signature bytes — a self-signed leaf
			// cert (common for test/dev certs) fails it for that reason,
			// which is a different problem than a broken signature and
			// deserves its own message instead of a misleading one.
			if !cert.IsCA {
				info.VerificationDetail = "Self-signed, but not marked as a certificate authority — this system won't treat it as a trust root regardless of its signature."
			} else if err := cert.CheckSignatureFrom(cert); err == nil {
				info.VerificationDetail = "Self-signed and internally consistent, but this system does not have it in its trust store."
			} else {
				info.VerificationDetail = "Self-signed, but its own signature does not verify."
			}
		default:
			info.VerificationDetail = "No issuing certificate was available to check this signature against — the server didn't send one and it couldn't be resolved locally."
		}

		infos = append(infos, info)
	}

	return infos
}

func certInfo(cert *x509.Certificate) SslCertificateInfo {
	keyBits := 0
	if rsaKey, ok := cert.PublicKey.(interface{ Size() int }); ok {
		keyBits = rsaKey.Size() * 8
	}

	return SslCertificateInfo{
		Subject:            cert.Subject.String(),
		Issuer:             cert.Issuer.String(),
		NotBefore:          cert.NotBefore.Format(time.RFC3339),
		NotAfter:           cert.NotAfter.Format(time.RFC3339),
		DaysUntilExpiry:    int(time.Until(cert.NotAfter).Hours() / 24),
		SerialNumber:       cert.SerialNumber.String(),
		SignatureAlgorithm: cert.SignatureAlgorithm.String(),
		PublicKeyAlgorithm: cert.PublicKeyAlgorithm.String(),
		KeyBits:            keyBits,
		Sans:               cert.DNSNames,
		IsCA:               cert.IsCA,
		FingerprintSha256:  formatFingerprint(sha256Sum(cert.Raw)),
		FingerprintSha1:    formatFingerprint(sha1Sum(cert.Raw)),
		FingerprintMd5:     formatFingerprint(md5Sum(cert.Raw)),
		Pem:                encodePEM(cert.Raw),
	}
}

func sha256Sum(data []byte) []byte { sum := sha256.Sum256(data); return sum[:] }
func sha1Sum(data []byte) []byte   { sum := sha1.Sum(data); return sum[:] }
func md5Sum(data []byte) []byte    { sum := md5.Sum(data); return sum[:] }

// formatFingerprint renders a hash as the "AA:BB:CC:..." form every
// certificate tool uses, instead of a plain hex string — colon-separated
// octets are what's easy to eyeball-compare against another tool's output.
func formatFingerprint(sum []byte) string {
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

func encodePEM(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// weakCipherMarkers are substrings of a cipher suite's name that indicate a
// scheme with a known, documented break — RC4 (banned from TLS by RFC 7465
// in 2015), DES/3DES (64-bit block size, vulnerable to birthday attacks),
// export-grade ciphers (the 1990s US export restriction relic behind FREAK
// and Logjam), and NULL (no encryption at all).
var weakCipherMarkers = []string{"RC4", "3DES", "DES", "EXPORT", "NULL"}

// weakSignatureMarkers flags certificates signed with a hash algorithm that
// has a demonstrated collision attack — SHA-1 (practical collision shown in
// 2017; browsers have rejected SHA-1-signed certs since) and MD5 (broken
// far earlier).
var weakSignatureMarkers = []string{"SHA1", "MD5", "MD2"}

const minRSAKeyBits = 2048

func buildWarnings(result SslCheckResult) []SecurityWarning {
	var warnings []SecurityWarning

	if result.IsExpired {
		warnings = append(warnings, SecurityWarning{
			Message: "Certificate has expired or is not yet valid.",
			Reason:  "An expired certificate gives no assurance that its issuing CA still vouches for it — browsers refuse the connection outright for exactly this reason.",
		})
	}
	if !result.HostnameMatches {
		warnings = append(warnings, SecurityWarning{
			Message: "Certificate does not cover this hostname.",
			Reason:  "A valid certificate for a different domain can still be misused to impersonate this site — hostname checking is what stops that specific man-in-the-middle setup.",
		})
	}
	if !result.ChainTrusted {
		warnings = append(warnings, SecurityWarning{
			Message: "Certificate chain is not trusted by this system.",
			Reason:  "The chain could not be verified up to a root CA this system already trusts, so the connection isn't authenticated by any recognized authority.",
		})
	}
	if len(result.Chain) > 0 && !result.IsExpired {
		daysLeft := result.Chain[0].DaysUntilExpiry
		if daysLeft >= 0 && daysLeft < expiryWarningDays {
			warnings = append(warnings, SecurityWarning{
				Message: "Certificate expires soon.",
				Reason:  "Renew before expiry — an unrenewed certificate causes an outage and a trust warning for every visitor the moment it lapses.",
			})
		}
	}

	if result.Protocol == "TLS 1.0" || result.Protocol == "TLS 1.1" {
		warnings = append(warnings, SecurityWarning{
			Message: "Outdated protocol version (" + result.Protocol + ") in use.",
			Reason:  "TLS 1.0 and 1.1 were formally deprecated by RFC 8996 in 2021; TLS 1.0 is also vulnerable to the BEAST attack against CBC-mode ciphers.",
		})
	}

	if containsAny(result.CipherSuite, weakCipherMarkers) {
		warnings = append(warnings, SecurityWarning{
			Message: "Weak or obsolete cipher suite in use (" + result.CipherSuite + ").",
			Reason:  "RC4 was banned from TLS by the IETF in 2015 (RFC 7465); export-grade and DES-based ciphers are what the FREAK and Logjam attacks specifically target to downgrade and break a connection.",
		})
	}

	if len(result.Chain) > 0 {
		leaf := result.Chain[0]
		if containsAny(leaf.SignatureAlgorithm, weakSignatureMarkers) {
			warnings = append(warnings, SecurityWarning{
				Message: "Certificate signed with a weak hash algorithm (" + leaf.SignatureAlgorithm + ").",
				Reason:  "A practical SHA-1 collision was demonstrated in 2017; major browsers have rejected SHA-1-signed certificates since, and MD5 was broken well before that.",
			})
		}
		if leaf.PublicKeyAlgorithm == "RSA" && leaf.KeyBits > 0 && leaf.KeyBits < minRSAKeyBits {
			warnings = append(warnings, SecurityWarning{
				Message: "RSA key smaller than 2048 bits.",
				Reason:  "NIST SP 800-52 sets 2048 bits as the minimum RSA key size for TLS — smaller keys are within reach of modern factoring attacks.",
			})
		}
	}

	return warnings
}

func containsAny(value string, markers []string) bool {
	upper := strings.ToUpper(value)
	for _, marker := range markers {
		if strings.Contains(upper, marker) {
			return true
		}
	}
	return false
}

func tlsVersionName(version uint16) string {
	switch version {
	case tls.VersionTLS13:
		return "TLS 1.3"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS10:
		return "TLS 1.0"
	default:
		return "Unknown"
	}
}
