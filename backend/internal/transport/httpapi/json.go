package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"go-ip-calculator/backend/internal/domain/subnet"
	"go-ip-calculator/backend/internal/repository"
)

type errorResponse struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func readJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(target)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	writeJSON(w, status, errorResponse{Error: apiError{Code: code, Message: message, Details: details}})
}

func handleError(w http.ResponseWriter, err error) {
	var coded subnet.CodeError
	if errors.As(err, &coded) {
		status := http.StatusBadRequest
		if coded.Code == "SUBNET_LIMIT_EXCEEDED" {
			status = http.StatusRequestEntityTooLarge
		}
		writeError(w, status, coded.Code, messageForCode(coded.Code, coded.Err), nil)
		return
	}

	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Calculation not found.", nil)
		return
	}

	if errors.Is(err, repository.ErrSSHProfileNotFound) {
		writeError(w, http.StatusNotFound, "SSH_PROFILE_NOT_FOUND", "This saved SSH connection no longer exists.", nil)
		return
	}

	if err != nil && err.Error() == "unsupported export format" {
		writeError(w, http.StatusBadRequest, "UNSUPPORTED_EXPORT_FORMAT", "Supported export formats are json, csv and txt.", nil)
		return
	}

	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unexpected server error.", nil)
}

// apiErrorFromErr mirrors handleError's classification, but returns the
// code/message pair instead of writing a response — a streaming handler
// can't send a normal error status once it has already started writing
// SSE events, so it needs to fold the error into the stream itself.
func apiErrorFromErr(err error) apiError {
	var coded subnet.CodeError
	if errors.As(err, &coded) {
		return apiError{Code: coded.Code, Message: messageForCode(coded.Code, coded.Err)}
	}
	return apiError{Code: "INTERNAL_ERROR", Message: "Unexpected server error."}
}

// writeSSEEvent writes one Server-Sent Events message. The caller is
// responsible for flushing afterwards so the client receives it immediately
// instead of waiting for Go's response buffering to fill up.
func writeSSEEvent(w http.ResponseWriter, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "data: %s\n\n", data)
}

// messageForCode returns the user-facing text for an error code. cause is
// the underlying Go error that produced it — appended verbatim for a
// handful of codes (SSH connect/auth) where the specific reason (a
// passphrase-protected key, "connection refused", the server's own
// rejection reason, ...) is exactly what the user needs to actually fix the
// problem; a generic canned sentence alone left no way to tell those apart.
// Left out for validation-style codes, where the canned message is already
// the complete, actionable answer and the raw Go error would just be noise.
func messageForCode(code string, cause error) string {
	switch code {
	case "INVALID_IP":
		return "Enter a valid IPv4 address."
	case "INVALID_MASK":
		return "Enter a valid netmask between 0 and 32 or dotted decimal format."
	case "INVALID_SECONDARY_MASK":
		return "Enter a valid secondary netmask."
	case "NON_CONTIGUOUS_MASK":
		return "Dotted decimal netmask must contain contiguous bits."
	case "SUBNET_LIMIT_EXCEEDED":
		return "Subnet result is larger than the configured limit."
	case "INVALID_REQUIRED_HOSTS":
		return "Required hosts must be greater than zero."
	case "INVALID_PORT":
		return "Enter a valid port between 1 and 65535."
	case "TOO_MANY_PORTS":
		return "Too many ports requested in a single scan."
	case "INVALID_HOST":
		return "Enter a valid IPv4 address or hostname."
	case "NETWORK_TOO_LARGE":
		return fmt.Sprintf("Combined scan targets exceed the %d address limit.", subnet.MaxScanHosts)
	case "INVALID_TARGET":
		return "Enter a valid IP, CIDR block, or range (e.g. 192.168.1.0/24, 192.168.1.1-254, 10.0.0.1-10.0.0.50)."
	case "TLS_CONNECTION_FAILED":
		return "Could not establish a TLS connection to this host and port."
	case "CAPTURE_UNAVAILABLE":
		return "Could not list network interfaces — is Npcap installed?"
	case "INVALID_INTERFACE":
		return "Select a network interface to capture on."
	case "CAPTURE_FAILED":
		return "Could not open this interface for capture — check that it's still connected, or try running the backend as Administrator."
	case "INVALID_FILTER":
		return "Invalid capture filter syntax."
	case "SMTP_CONNECT_FAILED":
		return "Could not connect to this mail server on the given port."
	case "INVALID_EMAIL":
		return "Enter a valid email address."
	case "INVALID_AUTH":
		return "Enter both a username and a password to authenticate, or leave both blank to skip login."
	case "SESSION_NOT_FOUND":
		return "This mail session no longer exists — start a new connection."
	case "SESSION_EXPIRED":
		return "This mail session expired from inactivity — start a new connection."
	case "INVALID_STAGE":
		return "That action isn't valid at the current step of the conversation."
	case "LISTEN_FAILED":
		return "Could not listen on this port — it may already be in use, or you may need administrator rights."
	case "FIREWALL_UNSUPPORTED":
		return "Firewall rule management is only supported on Windows."
	case "FIREWALL_COMMAND_FAILED":
		return "The firewall command failed to run — see the raw output for details."
	case "TOO_MANY_TARGETS":
		return "Too many target IP addresses in a single audit."
	case "JOB_NOT_FOUND":
		return "This audit job no longer exists — create a new one."
	case "INVALID_PORT_MODE":
		return "portMode must be \"common\", \"full\", or \"custom\", and origin must be \"local\" or \"ssh\"."
	case "INVALID_PORT_RANGE":
		return "Enter ports as a comma-separated list and/or ranges, e.g. \"22,80,443,1000-2000\"."
	case "SSH_CONNECT_FAILED":
		return appendCause("Could not connect to the SSH server — check the host, port, and that it's reachable.", cause)
	case "SSH_AUTH_FAILED":
		return appendCause("SSH authentication failed — check the username, password/key, and auth mode.", cause)
	case "INVALID_SSH_PROFILE":
		return "Enter a name, host, username, and a password or private key to save this connection."
	case "SSH_PROFILE_NOT_FOUND":
		return "This saved SSH connection no longer exists."
	default:
		return "Request is invalid."
	}
}

func appendCause(base string, cause error) string {
	if cause == nil {
		return base
	}
	return base + " (" + cause.Error() + ")"
}
