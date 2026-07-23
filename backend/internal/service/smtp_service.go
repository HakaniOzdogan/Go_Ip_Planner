package service

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	smtpDialTimeout = 5 * time.Second
	smtpStepTimeout = 10 * time.Second
	smtpMaxLineLen  = 8 * 1024
)

// emailPattern is a deliberately loose, best-effort check — not full RFC
// 5322 — matched to the same spirit as registrableDomain in whois_service.go:
// it only needs to catch obvious typos (missing "@", missing a dot in the
// domain), not reject every technically-unusual-but-valid address. Plus tags
// ("user+tag@domain.com") and subdomains ("user@mail.example.com") pass.
var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

type MailSendRequest struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	HeloName string `json:"heloName"`
	From     string `json:"from"`
	To       string `json:"to"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	// Username/Password are optional — many internal relays accept mail
	// from trusted networks without authentication. When both are blank,
	// Send skips AUTH entirely; when only one is set, that's a user
	// mistake (validateAuthCredentials rejects it) rather than "auth with
	// an empty username" or similar silently-wrong behavior.
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// MailStep records one exchange of the SMTP conversation: what this client
// sent and everything the server said back. Response holds every line of a
// multi-line reply (joined with "\n") rather than just the last one — an
// EHLO reply's "250-SIZE ...", "250-STARTTLS ..." lines are exactly the kind
// of detail a manual, "show me everything" panel like this exists for.
type MailStep struct {
	Command  string `json:"command"`
	Response string `json:"response"`
	Code     int    `json:"code"`
}

// MailSendResult carries the full transcript of a send attempt. Success and
// FailedAt (rather than a Go error) are how a mid-conversation SMTP
// rejection is reported — see Send's doc comment for why.
type MailSendResult struct {
	Host     string     `json:"host"`
	Port     int        `json:"port"`
	Steps    []MailStep `json:"steps"`
	Success  bool       `json:"success"`
	FailedAt string     `json:"failedAt,omitempty"`
}

type MailSenderService struct{}

func NewMailSenderService() *MailSenderService {
	return &MailSenderService{}
}

func validateEmail(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if !emailPattern.MatchString(trimmed) {
		return "", subnet.CodeError{Code: "INVALID_EMAIL", Err: errors.New("invalid email address")}
	}
	return trimmed, nil
}

// validateAuthCredentials treats "both blank" as "skip AUTH" and "exactly
// one blank" as a mistake worth rejecting up front — a request with a
// username but no password would otherwise silently try to log in with an
// empty password, which is a confusing way to fail. Password is
// intentionally not trimmed: unlike a username, a password can legitimately
// start or end with whitespace.
func validateAuthCredentials(username, password string) (string, string, error) {
	trimmedUser := strings.TrimSpace(username)
	if trimmedUser == "" && password == "" {
		return "", "", nil
	}
	if trimmedUser == "" || password == "" {
		return "", "", subnet.CodeError{Code: "INVALID_AUTH", Err: errors.New("both username and password are required to authenticate")}
	}
	return trimmedUser, password, nil
}

// readSMTPReply reads one full SMTP reply, which may span several lines.
// Per RFC 5321, every line starts with the same 3-digit code; a "-" right
// after the code means another line follows, a " " means this is the last
// one. All lines' text (after the code+separator) are joined with "\n" so
// callers keep the whole reply, e.g. every "250-SIZE ..." capability line
// an EHLO returns, not just the final "250 HELP".
func readSMTPReply(reader *bufio.Reader) (code int, text string, err error) {
	var lines []string
	for {
		raw, readErr := reader.ReadString('\n')
		trimmed := strings.TrimRight(raw, "\r\n")
		if trimmed == "" && readErr != nil {
			return 0, "", readErr
		}
		if len(trimmed) < 4 {
			return 0, "", fmt.Errorf("malformed SMTP reply line: %q", trimmed)
		}
		parsedCode, convErr := strconv.Atoi(trimmed[:3])
		if convErr != nil {
			return 0, "", fmt.Errorf("malformed SMTP reply code: %q", trimmed)
		}
		code = parsedCode
		lines = append(lines, trimmed[4:])

		separator := trimmed[3]
		if separator == ' ' {
			break
		}
		if separator != '-' {
			return 0, "", fmt.Errorf("malformed SMTP reply separator: %q", trimmed)
		}
		if readErr != nil {
			return 0, "", readErr
		}
	}
	return code, strings.Join(lines, "\n"), nil
}

// smtpExchange renews the connection's deadline, optionally writes one
// command line, and reads back the reply as a MailStep. The deadline is
// renewed here rather than once for the whole conversation because a
// multi-step SMTP exchange (EHLO → MAIL FROM → RCPT TO → DATA → body →
// QUIT) run against a slow server or a large body would otherwise trip a
// single global timeout partway through — each step gets its own budget
// instead.
func smtpExchange(conn net.Conn, reader *bufio.Reader, command string) (MailStep, error) {
	if err := conn.SetDeadline(time.Now().Add(smtpStepTimeout)); err != nil {
		return MailStep{}, err
	}
	if command != "" {
		if _, err := conn.Write([]byte(command + "\r\n")); err != nil {
			return MailStep{}, err
		}
	}
	code, text, err := readSMTPReply(reader)
	if err != nil {
		return MailStep{}, err
	}
	return MailStep{Command: command, Response: text, Code: code}, nil
}

// Send dials the target host on the given port and walks it through a
// plaintext SMTP conversation by hand — no net/smtp, no STARTTLS (this
// client never upgrades the connection; a server that requires TLS may
// reject MAIL FROM/RCPT TO/DATA after EHLO, which is expected and shown as
// a normal failed step, not a bug).
//
// Return contract mirrors WhoisService.Lookup: failure before any real
// protocol exchange happened (bad input, dial failure, greeting never
// read) comes back as a Go error with no steps to show. Once the greeting
// is read, the TCP/SMTP conversation is "live" — every following command's
// outcome, success or rejection, is recorded in Steps and reported via
// Success/FailedAt instead of error, because a server saying "550 Relay
// denied" is a valid protocol answer, not a Go-level failure.
func (s *MailSenderService) Send(ctx context.Context, req MailSendRequest) (MailSendResult, error) {
	host, err := validateHost(req.Host)
	if err != nil {
		return MailSendResult{}, err
	}
	port, err := validatePort(req.Port)
	if err != nil {
		return MailSendResult{}, err
	}
	from, err := validateEmail(req.From)
	if err != nil {
		return MailSendResult{}, err
	}
	to, err := validateEmail(req.To)
	if err != nil {
		return MailSendResult{}, err
	}
	username, password, err := validateAuthCredentials(req.Username, req.Password)
	if err != nil {
		return MailSendResult{}, err
	}
	heloName := strings.TrimSpace(req.HeloName)
	if heloName == "" {
		heloName = "localhost"
	}

	result := MailSendResult{Host: host, Port: port}

	dialCtx, cancel := context.WithTimeout(ctx, smtpDialTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(dialCtx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return result, subnet.CodeError{Code: "SMTP_CONNECT_FAILED", Err: err}
	}
	defer conn.Close()

	reader := bufio.NewReaderSize(conn, smtpMaxLineLen)

	greeting, err := smtpExchange(conn, reader, "")
	if err != nil {
		return result, subnet.CodeError{Code: "SMTP_CONNECT_FAILED", Err: err}
	}
	result.Steps = append(result.Steps, greeting)
	if greeting.Code >= 400 {
		result.FailedAt = "CONNECT"
		return result, nil
	}

	// runStepDisplay executes one command, appends it under displayCommand
	// (which may differ from the wire command — see the AUTH LOGIN block
	// below, where the actual base64 credential is never shown), and
	// reports whether the conversation should continue (2xx/3xx) or stop
	// here (4xx/5xx). A transport-level error (connection dropped
	// mid-conversation) is folded into a synthetic failed step rather than
	// a Go error, since by this point the caller already has a real
	// transcript worth showing.
	runStepDisplay := func(label, wireCommand, displayCommand string) bool {
		step, stepErr := smtpExchange(conn, reader, wireCommand)
		if stepErr != nil {
			result.Steps = append(result.Steps, MailStep{Command: displayCommand, Response: stepErr.Error(), Code: 0})
			result.FailedAt = label
			return false
		}
		step.Command = displayCommand
		result.Steps = append(result.Steps, step)
		if step.Code >= 400 {
			result.FailedAt = label
			return false
		}
		return true
	}
	runStep := func(label, command string) bool {
		return runStepDisplay(label, command, command)
	}

	ehloStep, err := smtpExchange(conn, reader, "EHLO "+heloName)
	if err != nil {
		result.Steps = append(result.Steps, MailStep{Command: "EHLO " + heloName, Response: err.Error(), Code: 0})
		result.FailedAt = "EHLO"
		return result, nil
	}
	result.Steps = append(result.Steps, ehloStep)
	if ehloStep.Code >= 500 {
		// Some older mail servers don't understand EHLO at all — a real
		// client falls back to the original HELO rather than giving up.
		if !runStep("HELO", "HELO "+heloName) {
			return result, nil
		}
	} else if ehloStep.Code >= 400 {
		result.FailedAt = "EHLO"
		return result, nil
	}

	// AUTH LOGIN: the classic two-prompt exchange — "AUTH LOGIN", then the
	// base64-encoded username and password sent one at a time, each in
	// reply to the server's own (also base64) "Username:"/"Password:"
	// prompt. The prompts themselves aren't decoded/checked here since all
	// this client needs from them is "some 334 line", not their text.
	// Credentials never appear in the transcript — the wire command (what
	// actually goes to the server) and the display command (what the user
	// sees) are deliberately different here, unlike every other step.
	if username != "" {
		if !runStep("AUTH LOGIN", "AUTH LOGIN") {
			return result, nil
		}
		usernameB64 := base64.StdEncoding.EncodeToString([]byte(username))
		if !runStepDisplay("AUTH LOGIN", usernameB64, "(username, base64-encoded — not shown)") {
			return result, nil
		}
		passwordB64 := base64.StdEncoding.EncodeToString([]byte(password))
		if !runStepDisplay("AUTH LOGIN", passwordB64, "(password, base64-encoded — not shown)") {
			return result, nil
		}
	}

	if !runStep("MAIL FROM", "MAIL FROM:<"+from+">") {
		return result, nil
	}
	if !runStep("RCPT TO", "RCPT TO:<"+to+">") {
		return result, nil
	}

	if !runStep("DATA", "DATA") {
		return result, nil
	}

	message := buildMessage(from, to, req.Subject, req.Body)
	if err := conn.SetDeadline(time.Now().Add(smtpStepTimeout)); err != nil {
		result.Steps = append(result.Steps, MailStep{Command: message, Response: err.Error()})
		result.FailedAt = "DATA"
		return result, nil
	}
	// The lone ".\r\n" here is the terminator, not part of the message —
	// it's what tells the server "that's the whole body, go ahead and
	// queue it" (RFC 5321 §4.1.1.4).
	if _, err := conn.Write([]byte(message + "\r\n.\r\n")); err != nil {
		result.Steps = append(result.Steps, MailStep{Command: message, Response: err.Error()})
		result.FailedAt = "DATA"
		return result, nil
	}
	code, text, err := readSMTPReply(reader)
	if err != nil {
		result.Steps = append(result.Steps, MailStep{Command: message, Response: err.Error()})
		result.FailedAt = "DATA"
		return result, nil
	}
	result.Steps = append(result.Steps, MailStep{Command: message, Response: text, Code: code})
	if code >= 400 {
		result.FailedAt = "DATA"
		return result, nil
	}

	// QUIT is best-effort: the message is already queued by the server at
	// this point, so a dropped connection during QUIT doesn't undo the
	// send — it just means the transcript ends without a "221 Bye" step.
	if quitStep, quitErr := smtpExchange(conn, reader, "QUIT"); quitErr == nil {
		result.Steps = append(result.Steps, quitStep)
	}

	result.Success = true
	return result, nil
}

// buildMessage assembles the RFC 5322 headers and body by hand — no
// net/mail, no MIME — since this panel only ever sends a plain-text
// message. Date uses RFC1123Z (the format RFC 5322 §3.3 requires: a
// numeric zone offset, not a name).
func buildMessage(from, to, subject, body string) string {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("\r\n")
	b.WriteString(dotStuff(body))
	return b.String()
}

// dotStuff escapes lines that start with "." so the DATA terminator
// ("\r\n.\r\n") can never be confused with a line of actual message
// content — a bare "." on its own line means "end of message" to the
// server, so a body line that happens to start with one gets a second "."
// prefixed, which the receiving server strips back off per RFC 5321.
func dotStuff(body string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, ".") {
			lines[i] = "." + line
		}
	}
	return strings.Join(lines, "\r\n")
}
