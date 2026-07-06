package service

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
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
		result.Chain = certInfoChain(chains[0])
	} else {
		if verifyErr != nil {
			result.ChainError = verifyErr.Error()
		}
		result.Chain = certInfoChain(state.PeerCertificates)
	}

	result.Warnings = buildWarnings(result)

	return result, nil
}

func certInfoChain(certs []*x509.Certificate) []SslCertificateInfo {
	infos := make([]SslCertificateInfo, 0, len(certs))
	for _, cert := range certs {
		infos = append(infos, certInfo(cert))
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
	}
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
