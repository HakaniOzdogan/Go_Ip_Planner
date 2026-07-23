package service

import (
	"context"
	"errors"
	"io"
	"net"
	"regexp"
	"strings"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	whoisDialTimeout = 5 * time.Second
	whoisMaxBytes    = 64 * 1024
)

type WhoisRequest struct {
	Domain string `json:"domain"`
}

// WhoisContact holds one of the three contact roles a WHOIS record can
// carry — Registrant (who the domain belongs to), Admin, and Tech. ICANN's
// registrar agreement standardizes these field names for gTLDs; ccTLD
// registries vary, but this is the shape the vast majority publish in.
type WhoisContact struct {
	Name         string `json:"name,omitempty"`
	Organization string `json:"organization,omitempty"`
	Street       string `json:"street,omitempty"`
	City         string `json:"city,omitempty"`
	State        string `json:"state,omitempty"`
	PostalCode   string `json:"postalCode,omitempty"`
	Country      string `json:"country,omitempty"`
	Phone        string `json:"phone,omitempty"`
	Fax          string `json:"fax,omitempty"`
	Email        string `json:"email,omitempty"`
}

// IsEmpty reports whether every field on this contact is blank — used to
// decide whether an Admin/Tech section is worth showing at all, since most
// registries omit it entirely rather than send an empty block.
func (c WhoisContact) IsEmpty() bool {
	return c == WhoisContact{}
}

type WhoisResult struct {
	Domain              string       `json:"domain"`
	QueriedServers      []string     `json:"queriedServers"`
	Registrar           string       `json:"registrar,omitempty"`
	RegistrarURL        string       `json:"registrarUrl,omitempty"`
	RegistrarIanaID     string       `json:"registrarIanaId,omitempty"`
	RegistrarAbuseEmail string       `json:"registrarAbuseEmail,omitempty"`
	RegistrarAbusePhone string       `json:"registrarAbusePhone,omitempty"`
	CreationDate        string       `json:"creationDate,omitempty"`
	UpdatedDate         string       `json:"updatedDate,omitempty"`
	ExpiryDate          string       `json:"expiryDate,omitempty"`
	Registrant          WhoisContact `json:"registrant"`
	Admin               WhoisContact `json:"admin"`
	Tech                WhoisContact `json:"tech"`
	NameServers         []string     `json:"nameServers,omitempty"`
	Ttl                 string       `json:"ttl,omitempty"`
	Statuses            []string     `json:"statuses,omitempty"`
	Dnssec              string       `json:"dnssec,omitempty"`
	Raw                 string       `json:"raw"`
}

type WhoisService struct{}

func NewWhoisService() *WhoisService {
	return &WhoisService{}
}

// Lookup follows the same chain a real whois client walks: ask IANA's root
// server which registry is authoritative for the TLD, ask that registry
// about the domain, and — because most gTLDs (.com, .net, ...) run "thin"
// WHOIS where the registry only names the sponsoring registrar — follow one
// more hop to the registrar's own server if it points to one. Each hop's
// raw text is kept, since WHOIS has no fixed schema and the structured
// fields below are a best-effort parse, not a guarantee.
func (s *WhoisService) Lookup(ctx context.Context, request WhoisRequest) (WhoisResult, error) {
	domain, err := normalizeWhoisDomain(request.Domain)
	if err != nil {
		return WhoisResult{}, err
	}

	tld := domain
	if idx := strings.LastIndex(domain, "."); idx != -1 {
		tld = domain[idx+1:]
	}

	var queried []string
	var rawParts []string

	ianaResp, err := queryWhoisServer(ctx, "whois.iana.org", tld)
	if err != nil {
		return WhoisResult{}, subnet.CodeError{Code: "WHOIS_LOOKUP_FAILED", Err: err}
	}
	queried = append(queried, "whois.iana.org")
	rawParts = append(rawParts, ianaResp)

	lastResp := ianaResp
	if registryServer := extractReferralServer(ianaResp); registryServer != "" {
		if resp, err := queryWhoisServer(ctx, registryServer, domain); err == nil {
			queried = append(queried, registryServer)
			rawParts = append(rawParts, resp)
			lastResp = resp

			if registrarServer := extractRegistrarWhoisServer(resp); registrarServer != "" && !containsServer(queried, registrarServer) {
				if resp2, err := queryWhoisServer(ctx, registrarServer, domain); err == nil {
					queried = append(queried, registrarServer)
					rawParts = append(rawParts, resp2)
					lastResp = resp2
				}
			}
		}
	}

	result := parseWhoisFields(lastResp)
	result.Domain = domain
	result.QueriedServers = queried
	result.Raw = strings.Join(rawParts, "\n\n----------\n\n")
	return result, nil
}

func containsServer(servers []string, target string) bool {
	for _, s := range servers {
		if strings.EqualFold(s, target) {
			return true
		}
	}
	return false
}

func queryWhoisServer(ctx context.Context, server, query string) (string, error) {
	queryCtx, cancel := context.WithTimeout(ctx, whoisDialTimeout)
	defer cancel()

	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(queryCtx, "tcp", net.JoinHostPort(server, "43"))
	if err != nil {
		return "", err
	}
	defer conn.Close()

	if deadline, ok := queryCtx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	if _, err := conn.Write([]byte(query + "\r\n")); err != nil {
		return "", err
	}

	data, err := io.ReadAll(io.LimitReader(conn, whoisMaxBytes))
	if len(data) == 0 && err != nil {
		return "", err
	}
	return string(data), nil
}

var referLinePattern = regexp.MustCompile(`(?im)^whois:\s*(\S+)`)

// extractReferralServer reads IANA's root response, which points at the
// TLD's authoritative registry via a "whois:" line.
func extractReferralServer(resp string) string {
	if m := referLinePattern.FindStringSubmatch(resp); len(m) == 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

var registrarWhoisPattern = regexp.MustCompile(`(?im)^Registrar WHOIS Server:\s*(\S+)`)

// extractRegistrarWhoisServer reads a registry's response for the sponsoring
// registrar's own WHOIS server — present on thin-WHOIS gTLDs like .com/.net,
// absent on thick-WHOIS registries that already hold full contact data.
func extractRegistrarWhoisServer(resp string) string {
	m := registrarWhoisPattern.FindStringSubmatch(resp)
	if len(m) != 2 {
		return ""
	}
	server := strings.TrimSpace(m[1])
	server = strings.TrimPrefix(server, "whois://")
	return server
}

// contactRolePrefixes maps a WHOIS label's leading word(s) to which contact
// block it belongs to — e.g. "Registrant Organization" and "Admin Email"
// both carry a role prefix followed by one of the fields below.
var contactRolePrefixes = []struct {
	prefix string
	role   string
}{
	{"registrant ", "registrant"},
	{"admin ", "admin"},
	{"administrative ", "admin"},
	{"tech ", "tech"},
	{"technical ", "tech"},
}

// classifyContactField splits a lowercased WHOIS key like "registrant
// postal code" into its role ("registrant") and remaining field name
// ("postal code"), so the caller can route it into the right WhoisContact.
func classifyContactField(key string) (role, field string, ok bool) {
	for _, p := range contactRolePrefixes {
		if rest, ok := strings.CutPrefix(key, p.prefix); ok {
			return p.role, strings.TrimSpace(rest), true
		}
	}
	return "", "", false
}

func contactForRole(result *WhoisResult, role string) *WhoisContact {
	switch role {
	case "registrant":
		return &result.Registrant
	case "admin":
		return &result.Admin
	case "tech":
		return &result.Tech
	default:
		return nil
	}
}

// applyContactField fills in one field of a contact block. Multiple
// "Street" lines are common (street, street 2, street 3) and are joined
// rather than overwritten; every other field keeps only the first value
// seen, since a repeated label after that is usually the same data restated
// by a later hop in the referral chain.
func applyContactField(contact *WhoisContact, field, value string) {
	switch field {
	case "name":
		if contact.Name == "" {
			contact.Name = value
		}
	case "organization", "org":
		if contact.Organization == "" {
			contact.Organization = value
		}
	case "street", "street address":
		if contact.Street == "" {
			contact.Street = value
		} else {
			contact.Street += ", " + value
		}
	case "city":
		if contact.City == "" {
			contact.City = value
		}
	case "state/province", "state", "province":
		if contact.State == "" {
			contact.State = value
		}
	case "postal code", "zip", "zip code":
		if contact.PostalCode == "" {
			contact.PostalCode = value
		}
	case "country":
		if contact.Country == "" {
			contact.Country = value
		}
	case "phone", "phone number":
		if contact.Phone == "" {
			contact.Phone = value
		}
	case "fax", "fax number":
		if contact.Fax == "" {
			contact.Fax = value
		}
	case "email":
		if contact.Email == "" {
			contact.Email = value
		}
	}
}

// parseWhoisFields does a best-effort line-by-line parse of raw WHOIS text.
// There is no standardized WHOIS schema — every registry/registrar formats
// its response differently — so this matches against the handful of label
// spellings actually seen in the wild rather than trusting a fixed format.
func parseWhoisFields(raw string) WhoisResult {
	var result WhoisResult
	seenNS := map[string]bool{}
	seenStatus := map[string]bool{}

	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if trimmed == "" || strings.HasPrefix(trimmed, "%") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		idx := strings.Index(trimmed, ":")
		if idx == -1 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(trimmed[:idx]))
		value := strings.TrimSpace(trimmed[idx+1:])
		if value == "" {
			continue
		}

		if role, field, ok := classifyContactField(key); ok {
			if contact := contactForRole(&result, role); contact != nil {
				applyContactField(contact, field, value)
			}
			continue
		}

		switch key {
		case "registrar":
			if result.Registrar == "" {
				result.Registrar = value
			}
		case "registrar url":
			if result.RegistrarURL == "" {
				result.RegistrarURL = value
			}
		case "registrar iana id":
			if result.RegistrarIanaID == "" {
				result.RegistrarIanaID = value
			}
		case "registrar abuse contact email":
			if result.RegistrarAbuseEmail == "" {
				result.RegistrarAbuseEmail = value
			}
		case "registrar abuse contact phone":
			if result.RegistrarAbusePhone == "" {
				result.RegistrarAbusePhone = value
			}
		case "creation date", "created date", "created on", "domain registration date", "registered on", "registered":
			if result.CreationDate == "" {
				result.CreationDate = value
			}
		case "updated date", "last updated on", "last modified", "modified":
			if result.UpdatedDate == "" {
				result.UpdatedDate = value
			}
		case "registry expiry date", "registrar registration expiration date", "expiry date", "expiration date", "expiration time", "paid-till", "renewal date":
			if result.ExpiryDate == "" {
				result.ExpiryDate = value
			}
		case "name server", "nserver", "nameserver", "nameservers":
			ns := strings.ToLower(strings.TrimSuffix(strings.Fields(value)[0], "."))
			if !seenNS[ns] {
				seenNS[ns] = true
				result.NameServers = append(result.NameServers, ns)
			}
		case "domain status", "status":
			if !seenStatus[value] {
				seenStatus[value] = true
				result.Statuses = append(result.Statuses, value)
			}
		case "dnssec":
			if result.Dnssec == "" {
				result.Dnssec = value
			}
		case "ttl", "domain ttl", "nserver ttl":
			if result.Ttl == "" {
				result.Ttl = value
			}
		}
	}

	return result
}

// normalizeWhoisDomain accepts anything from a bare domain to a full pasted
// URL (https://www.example.com/path?x=1) and reduces it to the bare
// registrable domain a WHOIS server expects — WHOIS only knows about
// registered domains, not arbitrary subdomains, so "www.example.com" has to
// become "example.com" or the server just replies "No match".
func normalizeWhoisDomain(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "https://")
	trimmed = strings.TrimPrefix(trimmed, "http://")
	if idx := strings.IndexAny(trimmed, "/?#"); idx != -1 {
		trimmed = trimmed[:idx]
	}
	if idx := strings.Index(trimmed, ":"); idx != -1 {
		trimmed = trimmed[:idx]
	}
	trimmed = strings.ToLower(strings.TrimSuffix(trimmed, "."))

	if trimmed == "" || len(trimmed) > maxDnsNameLen || !dnsNamePattern.MatchString(trimmed) {
		return "", subnet.CodeError{Code: "INVALID_HOST", Err: errors.New("invalid domain name")}
	}
	if !strings.Contains(trimmed, ".") {
		return "", subnet.CodeError{Code: "INVALID_HOST", Err: errors.New("domain must include a TLD, e.g. example.com")}
	}
	return registrableDomain(trimmed), nil
}

// knownSecondLevelSuffixes covers common two-part ccTLD suffixes (co.uk,
// com.tr, ...) where the registrable domain needs three labels instead of
// the usual two. A full Public Suffix List would be the complete answer,
// but WHOIS lookups only need to get the common cases right.
var knownSecondLevelSuffixes = map[string]bool{
	"co.uk": true, "org.uk": true, "ac.uk": true, "gov.uk": true, "me.uk": true,
	"com.tr": true, "gov.tr": true, "edu.tr": true, "org.tr": true,
	"com.au": true, "net.au": true, "org.au": true,
	"co.jp": true, "co.kr": true, "co.nz": true, "co.za": true, "co.in": true,
	"com.br": true, "com.mx": true, "com.cn": true, "com.ar": true,
}

func registrableDomain(host string) string {
	labels := strings.Split(host, ".")
	if len(labels) <= 2 {
		return host
	}
	lastTwo := strings.Join(labels[len(labels)-2:], ".")
	if knownSecondLevelSuffixes[lastTwo] && len(labels) >= 3 {
		return strings.Join(labels[len(labels)-3:], ".")
	}
	return lastTwo
}
