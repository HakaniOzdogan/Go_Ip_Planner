package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go-ip-calculator/backend/internal/service"
)

func (r *Router) createCalculation(w http.ResponseWriter, req *http.Request) {
	var input service.CalculateRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.CalculationService.Calculate(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, response)
}

func (r *Router) listCalculations(w http.ResponseWriter, req *http.Request) {
	limit := intQuery(req, "limit", 20)
	offset := intQuery(req, "offset", 0)

	response, err := r.deps.CalculationService.List(req.Context(), limit, offset)
	if err != nil {
		handleError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, response)
}

func (r *Router) calculationByID(w http.ResponseWriter, req *http.Request, tail string) {
	parts := strings.Split(tail, "/")
	id := parts[0]

	if id == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Calculation not found.", nil)
		return
	}

	if len(parts) == 2 && parts[1] == "export" && req.Method == http.MethodGet {
		r.exportCalculation(w, req, id)
		return
	}

	if len(parts) != 1 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found.", nil)
		return
	}

	switch req.Method {
	case http.MethodGet:
		response, err := r.deps.CalculationService.FindByID(req.Context(), id)
		if err != nil {
			handleError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, response)
	case http.MethodDelete:
		if err := r.deps.CalculationService.Delete(req.Context(), id); err != nil {
			handleError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case http.MethodPatch:
		var input service.FavoriteRequest
		if err := readJSON(req, &input); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
			return
		}
		if err := r.deps.CalculationService.SetFavorite(req.Context(), id, input); err != nil {
			handleError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed.", nil)
	}
}

func (r *Router) exportCalculation(w http.ResponseWriter, req *http.Request, id string) {
	format := req.URL.Query().Get("format")
	payload, contentType, extension, err := r.deps.CalculationService.Export(req.Context(), id, format)
	if err != nil {
		handleError(w, err)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id+"."+extension))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func (r *Router) suggestPlan(w http.ResponseWriter, req *http.Request) {
	var input service.SuggestPlanRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.PlanningService.Suggest(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) comparePlans(w http.ResponseWriter, req *http.Request) {
	var input service.ComparePlansRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.PlanningService.Compare(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) checkPort(w http.ResponseWriter, req *http.Request) {
	var input service.PortCheckRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.PortCheckService.CheckPort(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) scanPorts(w http.ResponseWriter, req *http.Request) {
	var input service.PortScanRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.PortCheckService.ScanPorts(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) scanNetwork(w http.ResponseWriter, req *http.Request) {
	var input service.NetworkScanRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.NetworkScanService.ScanNetwork(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

// streamNetworkScan is the Server-Sent Events counterpart of scanNetwork: it
// uses GET + query params (SSE's EventSource API can't send a POST body)
// and pushes one "host" event per completed probe, ending in a "done" or
// "error" event, so the frontend can render real progress instead of a
// spinner that gives no sense of how far along the scan is.
func (r *Router) streamNetworkScan(w http.ResponseWriter, req *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STREAMING_UNSUPPORTED", "Streaming responses are not supported.", nil)
		return
	}

	query := req.URL.Query()
	input := service.NetworkScanRequest{Targets: query.Get("targets")}
	if raw := strings.TrimSpace(query.Get("ports")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			port, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil {
				writeError(w, http.StatusBadRequest, "INVALID_PORT", "Ports must be a comma-separated list of numbers.", nil)
				return
			}
			input.Ports = append(input.Ports, port)
		}
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	events := make(chan service.ScanEvent, 32)
	done := make(chan error, 1)
	go func() {
		_, err := r.deps.NetworkScanService.ScanNetworkStream(req.Context(), input, events)
		done <- err
		close(events)
	}()

	for event := range events {
		writeSSEEvent(w, event)
		flusher.Flush()
	}

	// Validation errors (bad target syntax, too-large network, ...) surface
	// here rather than as a normal 4xx response, because the 200 + SSE
	// headers above are already committed by the time scan() can fail.
	if err := <-done; err != nil {
		apiErr := apiErrorFromErr(err)
		writeSSEEvent(w, service.ScanEvent{Type: "error", Code: apiErr.Code, Message: apiErr.Message})
		flusher.Flush()
	}
}

func (r *Router) checkSsl(w http.ResponseWriter, req *http.Request) {
	var input service.SslCheckRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.SslCheckService.CheckCertificate(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) checkDns(w http.ResponseWriter, req *http.Request) {
	var input service.DnsCheckRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.DnsCheckService.CheckPropagation(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) lookupWhois(w http.ResponseWriter, req *http.Request) {
	var input service.WhoisRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.WhoisService.Lookup(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) startMailSession(w http.ResponseWriter, req *http.Request) {
	var input service.StartSessionRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	response, err := r.deps.MailSenderService.StartSession(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

// mailSessionByID handles .../mail-send/sessions/{id}/advance — the only
// sub-route a session currently has, but kept as a path-tail dispatch (like
// calculationByID) rather than a flat route so a future addition (e.g. an
// explicit GET for session status) has somewhere to go.
func (r *Router) mailSessionByID(w http.ResponseWriter, req *http.Request, tail string) {
	parts := strings.Split(tail, "/")
	id := parts[0]

	if id == "" || len(parts) != 2 || parts[1] != "advance" || req.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found.", nil)
		return
	}

	var input service.AdvanceRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}
	input.SessionID = id

	response, err := r.deps.MailSenderService.Advance(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

// streamMailReceiver mirrors streamPacketCapture's SSE shape exactly:
// connecting the EventSource opens the listener, the handler blocks
// forwarding events until the client disconnects (ctx cancellation) or a
// fatal accept error occurs.
func (r *Router) streamMailReceiver(w http.ResponseWriter, req *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STREAMING_UNSUPPORTED", "Streaming responses are not supported.", nil)
		return
	}

	input := service.MailReceiverRequest{Port: intQuery(req, "port", 2525)}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	events := make(chan service.MailReceiverEvent, 64)
	done := make(chan error, 1)
	go func() {
		done <- r.deps.MailReceiverService.Listen(req.Context(), input, events)
		close(events)
	}()

	for event := range events {
		writeSSEEvent(w, event)
		flusher.Flush()
	}

	if err := <-done; err != nil {
		apiErr := apiErrorFromErr(err)
		writeSSEEvent(w, service.MailReceiverEvent{Type: "error", Code: apiErr.Code, Message: apiErr.Message})
		flusher.Flush()
	}
}

func (r *Router) mailReceiverAddressInfo(w http.ResponseWriter, req *http.Request) {
	writeJSON(w, http.StatusOK, r.deps.MailReceiverService.LocalAddressInfo())
}

func (r *Router) openFirewallRule(w http.ResponseWriter, req *http.Request) {
	var input service.FirewallRuleRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}
	response, err := r.deps.FirewallService.Open(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) closeFirewallRule(w http.ResponseWriter, req *http.Request) {
	var input service.FirewallRuleRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}
	response, err := r.deps.FirewallService.Close(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (r *Router) firewallRuleStatus(w http.ResponseWriter, req *http.Request) {
	input := service.FirewallRuleRequest{Port: intQuery(req, "port", 0)}
	response, err := r.deps.FirewallService.Status(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

// streamIDS mirrors streamPacketCapture's SSE shape exactly: connecting
// opens the monitor, the handler blocks forwarding events until the client
// disconnects (ctx cancellation) or a fatal capture error occurs.
func (r *Router) streamIDS(w http.ResponseWriter, req *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STREAMING_UNSUPPORTED", "Streaming responses are not supported.", nil)
		return
	}

	input := service.IDSMonitorRequest{Interface: req.URL.Query().Get("interface")}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	events := make(chan service.IDSEvent, 64)
	done := make(chan error, 1)
	go func() {
		done <- r.deps.IDSService.StartMonitoring(req.Context(), input, events)
		close(events)
	}()

	for event := range events {
		writeSSEEvent(w, event)
		flusher.Flush()
	}

	if err := <-done; err != nil {
		apiErr := apiErrorFromErr(err)
		writeSSEEvent(w, service.IDSEvent{Type: "error", Code: apiErr.Code, Message: apiErr.Message})
		flusher.Flush()
	}
}

func (r *Router) createBulkAuditJob(w http.ResponseWriter, req *http.Request) {
	var input service.BulkPortAuditRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	jobID, targetCount, portsTotal, err := r.deps.BulkPortAuditService.CreateJob(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"jobId":       jobID,
		"targetCount": targetCount,
		"portsTotal":  portsTotal,
	})
}

// bulkAuditJobByID handles .../bulk-audit/jobs/{id}/stream — the only
// sub-route a job currently has, kept as a path-tail dispatch (like
// mailSessionByID) for consistency with the rest of this router.
func (r *Router) bulkAuditJobByID(w http.ResponseWriter, req *http.Request, tail string) {
	parts := strings.Split(tail, "/")
	id := parts[0]

	if id == "" || len(parts) != 2 || parts[1] != "stream" || req.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found.", nil)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STREAMING_UNSUPPORTED", "Streaming responses are not supported.", nil)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	events := make(chan service.BulkAuditEvent, 128)
	done := make(chan error, 1)
	go func() {
		done <- r.deps.BulkPortAuditService.RunJob(req.Context(), id, events)
		close(events)
	}()

	for event := range events {
		writeSSEEvent(w, event)
		flusher.Flush()
	}

	if err := <-done; err != nil {
		apiErr := apiErrorFromErr(err)
		writeSSEEvent(w, service.BulkAuditEvent{Type: "error", Code: apiErr.Code, Message: apiErr.Message})
		flusher.Flush()
	}
}

func (r *Router) createCalibrationJob(w http.ResponseWriter, req *http.Request) {
	var input service.BulkPortAuditRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	jobID, targetCount, err := r.deps.BulkPortAuditService.CreateCalibrationJob(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"jobId":       jobID,
		"targetCount": targetCount,
	})
}

// calibrationJobByID handles .../bulk-audit/calibrate/{id}/stream — same
// path-tail dispatch and SSE skeleton as bulkAuditJobByID.
func (r *Router) calibrationJobByID(w http.ResponseWriter, req *http.Request, tail string) {
	parts := strings.Split(tail, "/")
	id := parts[0]

	if id == "" || len(parts) != 2 || parts[1] != "stream" || req.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found.", nil)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STREAMING_UNSUPPORTED", "Streaming responses are not supported.", nil)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	events := make(chan service.CalibrationEvent, 128)
	done := make(chan error, 1)
	go func() {
		done <- r.deps.BulkPortAuditService.RunCalibration(req.Context(), id, events)
		close(events)
	}()

	for event := range events {
		writeSSEEvent(w, event)
		flusher.Flush()
	}

	if err := <-done; err != nil {
		apiErr := apiErrorFromErr(err)
		writeSSEEvent(w, service.CalibrationEvent{Type: "error", Code: apiErr.Code, Message: apiErr.Message})
		flusher.Flush()
	}
}

func (r *Router) testSSHConnection(w http.ResponseWriter, req *http.Request) {
	var input service.BulkPortAuditRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	if err := r.deps.BulkPortAuditService.TestSSHConnection(req.Context(), input); err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// connectSSH is the persistent version of "Bağlantıyı Kur" — the
// connection it opens stays alive on BulkPortAuditService and is reused by
// scan jobs/calibration runs against the same server, instead of being
// closed right after this request the way testSSHConnection's is.
func (r *Router) connectSSH(w http.ResponseWriter, req *http.Request) {
	var input service.BulkPortAuditRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	if err := r.deps.BulkPortAuditService.ConnectSSH(req.Context(), input); err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (r *Router) disconnectSSH(w http.ResponseWriter, req *http.Request) {
	r.deps.BulkPortAuditService.DisconnectSSH()
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (r *Router) sshConnectionStatus(w http.ResponseWriter, req *http.Request) {
	connected, key := r.deps.BulkPortAuditService.SSHConnectionStatus()
	writeJSON(w, http.StatusOK, map[string]any{"connected": connected, "key": key})
}

func (r *Router) createSSHProfile(w http.ResponseWriter, req *http.Request) {
	var input service.SaveSSHProfileRequest
	if err := readJSON(req, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.", nil)
		return
	}

	profile, err := r.deps.SSHProfileService.Save(req.Context(), input)
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (r *Router) listSSHProfiles(w http.ResponseWriter, req *http.Request) {
	profiles, err := r.deps.SSHProfileService.List(req.Context())
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": profiles})
}

func (r *Router) sshProfileByID(w http.ResponseWriter, req *http.Request, tail string) {
	parts := strings.Split(tail, "/")
	id := parts[0]

	if id == "" || len(parts) != 1 || req.Method != http.MethodDelete {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found.", nil)
		return
	}

	if err := r.deps.SSHProfileService.Delete(req.Context(), id); err != nil {
		handleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (r *Router) listCaptureInterfaces(w http.ResponseWriter, req *http.Request) {
	interfaces, err := r.deps.PacketCaptureService.ListInterfaces()
	if err != nil {
		handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, interfaces)
}

// streamCaptureActivity mirrors streamNetworkScan's SSE shape, but pushes one
// event per second (all interfaces' rates at once) instead of one per host.
func (r *Router) streamCaptureActivity(w http.ResponseWriter, req *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STREAMING_UNSUPPORTED", "Streaming responses are not supported.", nil)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	events := make(chan service.ActivityEvent, 8)
	done := make(chan error, 1)
	go func() {
		done <- r.deps.PacketCaptureService.StreamInterfaceActivity(req.Context(), events)
		close(events)
	}()

	for event := range events {
		writeSSEEvent(w, event)
		flusher.Flush()
	}

	if err := <-done; err != nil {
		apiErr := apiErrorFromErr(err)
		writeSSEEvent(w, service.ActivityEvent{Type: "error", Code: apiErr.Code, Message: apiErr.Message})
		flusher.Flush()
	}
}

// streamPacketCapture mirrors streamNetworkScan's SSE shape exactly — one
// event per packet instead of per host, same reasoning for GET+query params.
func (r *Router) streamPacketCapture(w http.ResponseWriter, req *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STREAMING_UNSUPPORTED", "Streaming responses are not supported.", nil)
		return
	}

	query := req.URL.Query()
	input := service.PacketCaptureRequest{
		Interface: query.Get("interface"),
		Filter:    query.Get("filter"),
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	events := make(chan service.CaptureEvent, 64)
	done := make(chan error, 1)
	go func() {
		done <- r.deps.PacketCaptureService.StartCaptureStream(req.Context(), input, events)
		close(events)
	}()

	for event := range events {
		writeSSEEvent(w, event)
		flusher.Flush()
	}

	if err := <-done; err != nil {
		apiErr := apiErrorFromErr(err)
		writeSSEEvent(w, service.CaptureEvent{Type: "error", Code: apiErr.Code, Message: apiErr.Message})
		flusher.Flush()
	}
}

// streamPacketSend mirrors streamPacketCapture's SSE shape: one GET request
// both injects the hand-built packet and streams back whatever reply (if
// any) arrives within the listen window, ending in "timeout", "done", or
// "error".
func (r *Router) streamPacketSend(w http.ResponseWriter, req *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STREAMING_UNSUPPORTED", "Streaming responses are not supported.", nil)
		return
	}

	query := req.URL.Query()
	input := service.PacketSendRequest{
		Interface: query.Get("interface"),
		Protocol:  query.Get("protocol"),
		DstIP:     query.Get("dstIp"),
		DstPort:   intQuery(req, "dstPort", 0),
		SrcPort:   intQuery(req, "srcPort", 0),
		Payload:   query.Get("payload"),
	}
	if raw := strings.TrimSpace(query.Get("flags")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if part = strings.TrimSpace(part); part != "" {
				input.Flags = append(input.Flags, part)
			}
		}
	}
	if seq, err := strconv.ParseUint(query.Get("seq"), 10, 32); err == nil {
		input.Seq = uint32(seq)
	}
	if ack, err := strconv.ParseUint(query.Get("ack"), 10, 32); err == nil {
		input.Ack = uint32(ack)
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	events := make(chan service.SendEvent, 16)
	done := make(chan error, 1)
	go func() {
		done <- r.deps.PacketSenderService.SendAndListen(req.Context(), input, events)
		close(events)
	}()

	for event := range events {
		writeSSEEvent(w, event)
		flusher.Flush()
	}

	if err := <-done; err != nil {
		apiErr := apiErrorFromErr(err)
		writeSSEEvent(w, service.SendEvent{Type: "error", Code: apiErr.Code, Message: apiErr.Message})
		flusher.Flush()
	}
}

func intQuery(req *http.Request, key string, fallback int) int {
	value := strings.TrimSpace(req.URL.Query().Get(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
