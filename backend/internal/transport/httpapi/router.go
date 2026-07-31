package httpapi

import (
	"net/http"
	"strings"

	"go-ip-calculator/backend/internal/service"
)

// Dependencies wires the concrete services a Router call out to. Handlers
// never construct services themselves, so main.go stays the only place that
// decides what a request handler actually talks to (real DB vs. a test double).
type Dependencies struct {
	CalculationService   *service.CalculationService
	PlanningService      *service.PlanningService
	PortCheckService     *service.PortCheckService
	NetworkScanService   *service.NetworkScanService
	SslCheckService      *service.SslCheckService
	DnsCheckService      *service.DnsCheckService
	WhoisService         *service.WhoisService
	MailSenderService    *service.MailSenderService
	MailReceiverService  *service.MailReceiverService
	FirewallService      *service.FirewallService
	IDSService           *service.IDSService
	BulkPortAuditService *service.BulkPortAuditService
	SSHProfileService    *service.SSHProfileService
	PacketCaptureService *service.PacketCaptureService
	PacketSenderService  *service.PacketSenderService
	AllowedOrigins       []string
}

// Router is a single http.Handler that dispatches by path/method itself,
// instead of pulling in a routing library — the endpoint set is small and
// fixed, so a chain of string comparisons in ServeHTTP is enough.
type Router struct {
	deps Dependencies
}

func NewRouter(deps Dependencies) http.Handler {
	router := &Router{deps: deps}
	return router.withMiddleware()
}

// withMiddleware wraps ServeHTTP so panics in any handler are recovered
// before the process crashes, and every response gets CORS headers applied
// even for endpoints added later — middleware order matters: recover is
// outermost so it also catches anything corsMiddleware itself might panic on.
func (r *Router) withMiddleware() http.Handler {
	return recoverMiddleware(corsMiddleware(r.deps.AllowedOrigins, http.HandlerFunc(r.ServeHTTP)))
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	// Trailing slashes are normalized away so "/api/v1/port-scan" and
	// "/api/v1/port-scan/" resolve to the same route.
	path := strings.TrimSuffix(req.URL.Path, "/")
	if path == "" {
		path = "/"
	}

	// Browsers send a CORS preflight OPTIONS request before the real one;
	// it carries no body and just needs a 204 so the browser proceeds with
	// the actual GET/POST.
	if req.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if path == "/healthz" && req.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}

	// Same path, two verbs: POST creates a calculation, GET lists them.
	if path == "/api/v1/ip-calculations" {
		switch req.Method {
		case http.MethodPost:
			r.createCalculation(w, req)
		case http.MethodGet:
			r.listCalculations(w, req)
		default:
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed.", nil)
		}
		return
	}

	// Everything under .../ip-calculations/{id}(/export) is handled by one
	// function that inspects the remaining path segments itself.
	if strings.HasPrefix(path, "/api/v1/ip-calculations/") {
		r.calculationByID(w, req, strings.TrimPrefix(path, "/api/v1/ip-calculations/"))
		return
	}

	if path == "/api/v1/ip-plans/suggest" && req.Method == http.MethodPost {
		r.suggestPlan(w, req)
		return
	}

	if path == "/api/v1/ip-plans/compare" && req.Method == http.MethodPost {
		r.comparePlans(w, req)
		return
	}

	if path == "/api/v1/port-check" && req.Method == http.MethodPost {
		r.checkPort(w, req)
		return
	}

	if path == "/api/v1/port-scan" && req.Method == http.MethodPost {
		r.scanPorts(w, req)
		return
	}

	// Network Scanner panel: expands a target spec into hosts and probes
	// each one. The GET variant streams progress over SSE; EventSource (the
	// browser API that consumes it) can only issue GET requests.
	if path == "/api/v1/network-scan" && req.Method == http.MethodPost {
		r.scanNetwork(w, req)
		return
	}

	if path == "/api/v1/network-scan/stream" && req.Method == http.MethodGet {
		r.streamNetworkScan(w, req)
		return
	}

	if path == "/api/v1/ssl-check" && req.Method == http.MethodPost {
		r.checkSsl(w, req)
		return
	}

	if path == "/api/v1/dns-check" && req.Method == http.MethodPost {
		r.checkDns(w, req)
		return
	}

	if path == "/api/v1/whois" && req.Method == http.MethodPost {
		r.lookupWhois(w, req)
		return
	}

	if path == "/api/v1/mail-send/sessions" && req.Method == http.MethodPost {
		r.startMailSession(w, req)
		return
	}

	// Everything under .../mail-send/sessions/{id}/... is handled by one
	// function that inspects the remaining path segments itself, the same
	// pattern as the ip-calculations/{id}(/export) branch above.
	if strings.HasPrefix(path, "/api/v1/mail-send/sessions/") {
		r.mailSessionByID(w, req, strings.TrimPrefix(path, "/api/v1/mail-send/sessions/"))
		return
	}

	// Mail Receiver: same GET+SSE shape as Packet Capture's stream — there
	// is no separate start/stop endpoint, connecting the EventSource opens
	// the listener and closing it (ctx cancellation) shuts it down.
	if path == "/api/v1/mail-receiver/stream" && req.Method == http.MethodGet {
		r.streamMailReceiver(w, req)
		return
	}

	if path == "/api/v1/mail-receiver/address-info" && req.Method == http.MethodGet {
		r.mailReceiverAddressInfo(w, req)
		return
	}

	if path == "/api/v1/firewall/open" && req.Method == http.MethodPost {
		r.openFirewallRule(w, req)
		return
	}

	if path == "/api/v1/firewall/close" && req.Method == http.MethodPost {
		r.closeFirewallRule(w, req)
		return
	}

	if path == "/api/v1/firewall/status" && req.Method == http.MethodGet {
		r.firewallRuleStatus(w, req)
		return
	}

	// IDS Monitor: same GET+SSE lifecycle as Packet Capture's stream —
	// connecting opens an independent pcap handle on the chosen interface,
	// disconnecting closes it.
	if path == "/api/v1/ids/stream" && req.Method == http.MethodGet {
		r.streamIDS(w, req)
		return
	}

	if path == "/api/v1/bulk-audit/jobs" && req.Method == http.MethodPost {
		r.createBulkAuditJob(w, req)
		return
	}

	// .../bulk-audit/jobs/{id}/stream — same path-tail dispatch as
	// ip-calculations/{id}(/export).
	if strings.HasPrefix(path, "/api/v1/bulk-audit/jobs/") {
		r.bulkAuditJobByID(w, req, strings.TrimPrefix(path, "/api/v1/bulk-audit/jobs/"))
		return
	}

	// "Bağlantıyı Kur" — connects and authenticates only, no session/scan.
	if path == "/api/v1/bulk-audit/ssh/test" && req.Method == http.MethodPost {
		r.testSSHConnection(w, req)
		return
	}

	// Persistent connection: connect (kept alive + reused by later jobs),
	// disconnect, and status (so the frontend can restore "Bağlı" state).
	if path == "/api/v1/bulk-audit/ssh/connect" && req.Method == http.MethodPost {
		r.connectSSH(w, req)
		return
	}
	if path == "/api/v1/bulk-audit/ssh/disconnect" && req.Method == http.MethodPost {
		r.disconnectSSH(w, req)
		return
	}
	if path == "/api/v1/bulk-audit/ssh/status" && req.Method == http.MethodGet {
		r.sshConnectionStatus(w, req)
		return
	}

	// Saved SSH connections: POST to save, GET to list.
	if path == "/api/v1/bulk-audit/ssh/profiles" {
		switch req.Method {
		case http.MethodPost:
			r.createSSHProfile(w, req)
		case http.MethodGet:
			r.listSSHProfiles(w, req)
		default:
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed.", nil)
		}
		return
	}

	if strings.HasPrefix(path, "/api/v1/bulk-audit/ssh/profiles/") {
		r.sshProfileByID(w, req, strings.TrimPrefix(path, "/api/v1/bulk-audit/ssh/profiles/"))
		return
	}

	// "Sınırları Tespit Et" — measures real RTT/rate limits per target
	// before the actual scan, same register-then-stream job split as
	// /bulk-audit/jobs above.
	if path == "/api/v1/bulk-audit/calibrate" && req.Method == http.MethodPost {
		r.createCalibrationJob(w, req)
		return
	}

	if strings.HasPrefix(path, "/api/v1/bulk-audit/calibrate/") {
		r.calibrationJobByID(w, req, strings.TrimPrefix(path, "/api/v1/bulk-audit/calibrate/"))
		return
	}

	if path == "/api/v1/packet-capture/interfaces" && req.Method == http.MethodGet {
		r.listCaptureInterfaces(w, req)
		return
	}

	// Wireshark-style start screen: a background stream of per-interface
	// packet-rate samples so the interface list can show a live/idle
	// indicator before the user has picked one to actually capture on.
	if path == "/api/v1/packet-capture/activity" && req.Method == http.MethodGet {
		r.streamCaptureActivity(w, req)
		return
	}

	// Packet Capture panel: same SSE pattern as Network Scanner's stream —
	// GET + query params because EventSource can't send a POST body.
	if path == "/api/v1/packet-capture/stream" && req.Method == http.MethodGet {
		r.streamPacketCapture(w, req)
		return
	}

	// Packet Sender: same GET+query-param SSE shape as the capture stream —
	// one request both injects the packet and streams back whatever reply
	// (if any) arrives within the listen window.
	if path == "/api/v1/packet-sender/send" && req.Method == http.MethodGet {
		r.streamPacketSend(w, req)
		return
	}

	writeError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found.", nil)
}
