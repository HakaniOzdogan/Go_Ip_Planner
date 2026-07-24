package service

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	smtpDialTimeout        = 5 * time.Second
	smtpStepTimeout        = 10 * time.Second
	smtpMaxLineLen         = 8 * 1024
	mailSessionIdleTimeout = 5 * time.Minute
)

// emailPattern is a deliberately loose, best-effort check — not full RFC
// 5322 — matched to the same spirit as registrableDomain in whois_service.go:
// it only needs to catch obvious typos (missing "@", missing a dot in the
// domain), not reject every technically-unusual-but-valid address. Plus tags
// ("user+tag@domain.com") and subdomains ("user@mail.example.com") pass.
var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// Stage values name the one action a session is currently waiting on.
// Advance rejects any request whose Action doesn't match the current
// stage — the whole point of the interactive panel is that the user
// decides, one confirmed step at a time, whether to continue.
const (
	stageEHLO     = "EHLO"
	stageAUTH     = "AUTH"
	stageMailFrom = "MAIL_FROM"
	stageRcptTo   = "RCPT_TO"
	stageData     = "DATA"
)

type StartSessionRequest struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	HeloName string `json:"heloName"`
}

// AdvanceRequest carries whichever fields the current stage needs; fields
// irrelevant to the stage the session is actually in are simply ignored
// (e.g. Subject/Body only matter once Stage == DATA).
type AdvanceRequest struct {
	SessionID string `json:"sessionId"`
	Action    string `json:"action"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Subject   string `json:"subject,omitempty"`
	Body      string `json:"body,omitempty"`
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

// SessionStepResult is returned by both StartSession and Advance. Steps
// holds only what this one call produced — the frontend accumulates its
// own running transcript across calls. Stage is the next action the
// session is waiting on ("" once Done). Success/FailedAt (rather than a Go
// error) are how a mid-conversation SMTP rejection is reported — see
// Advance's doc comment for why.
type SessionStepResult struct {
	SessionID string     `json:"sessionId,omitempty"`
	Steps     []MailStep `json:"steps"`
	Stage     string     `json:"stage,omitempty"`
	Done      bool       `json:"done"`
	Success   bool       `json:"success"`
	FailedAt  string     `json:"failedAt,omitempty"`
}

// mailSession is one open, in-progress SMTP conversation. Its own mutex
// guards the connection/reader/stage so two overlapping Advance calls on
// the same session (a doubled click, a retried request) can't interleave
// writes on the same socket.
type mailSession struct {
	mu           sync.Mutex
	conn         net.Conn
	reader       *bufio.Reader
	heloName     string
	from         string
	to           string
	stage        string
	lastActivity time.Time
	closed       bool
}

func (sess *mailSession) close() {
	if sess.closed {
		return
	}
	sess.closed = true
	_ = sess.conn.Close()
}

// MailSenderService holds every in-progress mail session, keyed by a
// random ID handed back to the caller. Unlike the rest of this package's
// services, this one is stateful on purpose: an interactive, one-step-at-
// a-time SMTP conversation only works if the TCP connection survives
// between separate HTTP requests.
type MailSenderService struct {
	mu       sync.Mutex
	sessions map[string]*mailSession
}

func NewMailSenderService() *MailSenderService {
	return &MailSenderService{sessions: make(map[string]*mailSession)}
}

// newSessionID returns a random, unguessable 32-character hex string — this
// key is effectively a handle to an open (and possibly authenticated) TCP
// connection, so it must not be something a caller could enumerate.
func newSessionID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *MailSenderService) store(id string, sess *mailSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[id] = sess
}

func (s *MailSenderService) drop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
}

// takeSession looks up a session by ID, evicting it first if it's been
// idle past mailSessionIdleTimeout — an abandoned browser tab shouldn't
// keep a TCP connection (worse, an authenticated one) open forever, and
// this project has no background sweeper goroutine, so eviction happens
// lazily on the next access instead.
func (s *MailSenderService) takeSession(id string) (*mailSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, subnet.CodeError{Code: "SESSION_NOT_FOUND", Err: errors.New("mail session not found")}
	}
	if time.Since(sess.lastActivity) > mailSessionIdleTimeout {
		delete(s.sessions, id)
		sess.mu.Lock()
		sess.close()
		sess.mu.Unlock()
		return nil, subnet.CodeError{Code: "SESSION_EXPIRED", Err: errors.New("mail session expired from inactivity")}
	}
	return sess, nil
}

// stageAllowsAction is the whole ordering rule: a request's Action must
// match what the session is actually waiting on. AUTH is the only stage
// with two valid actions, since authenticating is optional.
func stageAllowsAction(stage, action string) bool {
	switch stage {
	case stageEHLO:
		return action == "EHLO"
	case stageAUTH:
		return action == "AUTH" || action == "SKIP_AUTH"
	case stageMailFrom:
		return action == "MAIL_FROM"
	case stageRcptTo:
		return action == "RCPT_TO"
	case stageData:
		return action == "DATA"
	default:
		return false
	}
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
// renewed here rather than once for the whole conversation because an
// interactive, user-paced SMTP session (the user might sit on the AUTH or
// DATA screen for a while before clicking "continue") would otherwise trip
// a single global timeout while just waiting on the user — each step gets
// its own fresh budget instead.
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

// StartSession dials the target host on the given port and reads the
// greeting — nothing more. Failure here (bad input, dial failure, greeting
// never read) comes back as a plain Go error with no session created,
// mirroring WhoisService.Lookup's failed-first-hop behavior. Once the
// greeting is read, an interactive session exists: the caller drives it
// forward one confirmed Advance call at a time.
func (s *MailSenderService) StartSession(ctx context.Context, req StartSessionRequest) (SessionStepResult, error) {
	host, err := validateHost(req.Host)
	if err != nil {
		return SessionStepResult{}, err
	}
	port, err := validatePort(req.Port)
	if err != nil {
		return SessionStepResult{}, err
	}
	heloName := strings.TrimSpace(req.HeloName)
	if heloName == "" {
		heloName = "localhost"
	}

	dialCtx, cancel := context.WithTimeout(ctx, smtpDialTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(dialCtx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return SessionStepResult{}, subnet.CodeError{Code: "SMTP_CONNECT_FAILED", Err: err}
	}

	reader := bufio.NewReaderSize(conn, smtpMaxLineLen)
	greeting, err := smtpExchange(conn, reader, "")
	if err != nil {
		_ = conn.Close()
		return SessionStepResult{}, subnet.CodeError{Code: "SMTP_CONNECT_FAILED", Err: err}
	}
	if greeting.Code >= 400 {
		_ = conn.Close()
		return SessionStepResult{Steps: []MailStep{greeting}, Done: true, FailedAt: "CONNECT"}, nil
	}

	id, err := newSessionID()
	if err != nil {
		_ = conn.Close()
		return SessionStepResult{}, subnet.CodeError{Code: "SMTP_CONNECT_FAILED", Err: err}
	}

	sess := &mailSession{conn: conn, reader: reader, heloName: heloName, stage: stageEHLO, lastActivity: time.Now()}
	s.store(id, sess)

	return SessionStepResult{SessionID: id, Steps: []MailStep{greeting}, Stage: stageEHLO}, nil
}

// Advance executes exactly the one step the session is currently waiting
// on. A validation error (bad email, mismatched AUTH fields) is returned
// as a plain Go error without touching the session — the connection and
// stage are untouched, so the user can just fix the field and retry. A
// protocol-level rejection (4xx/5xx, or the connection dropping) is never
// a Go error once the session exists — see StartSession's doc comment —
// it's reported via Success/FailedAt, and the session is closed and
// removed since there's no reason to keep a dead conversation open.
func (s *MailSenderService) Advance(_ context.Context, req AdvanceRequest) (SessionStepResult, error) {
	sess, err := s.takeSession(req.SessionID)
	if err != nil {
		return SessionStepResult{}, err
	}

	sess.mu.Lock()
	defer sess.mu.Unlock()

	if req.Action == "ABORT" {
		sess.close()
		s.drop(req.SessionID)
		return SessionStepResult{Steps: []MailStep{}, Done: true}, nil
	}

	if !stageAllowsAction(sess.stage, req.Action) {
		return SessionStepResult{}, subnet.CodeError{Code: "INVALID_STAGE", Err: fmt.Errorf("stage %q does not accept action %q", sess.stage, req.Action)}
	}

	// Steps starts as a non-nil empty slice (not the zero value's nil) so
	// a call that produces no exchange at all — SKIP_AUTH — still
	// marshals as steps:[] rather than steps:null, which JS can spread
	// unconditionally on the receiving end.
	result := SessionStepResult{Stage: sess.stage, Steps: []MailStep{}}

	// runStepDisplay appends one exchange under displayCommand (which may
	// differ from the wire command — see AUTH LOGIN below, where the
	// actual base64 credential is never shown) and reports whether the
	// conversation can continue (2xx/3xx) or must stop (4xx/5xx). A
	// transport-level error is still recorded as a step so the caller has
	// something to show, and is signaled back via the second return value.
	runStepDisplay := func(wireCommand, displayCommand string) (bool, error) {
		step, stepErr := smtpExchange(sess.conn, sess.reader, wireCommand)
		if stepErr != nil {
			result.Steps = append(result.Steps, MailStep{Command: displayCommand, Response: stepErr.Error()})
			return false, stepErr
		}
		step.Command = displayCommand
		result.Steps = append(result.Steps, step)
		return step.Code < 400, nil
	}
	runStep := func(command string) (bool, error) {
		return runStepDisplay(command, command)
	}
	fail := func(label string) (SessionStepResult, error) {
		result.FailedAt = label
		result.Done = true
		result.Stage = ""
		sess.close()
		s.drop(req.SessionID)
		return result, nil
	}

	switch sess.stage {
	case stageEHLO:
		ok, ioErr := runStep("EHLO " + sess.heloName)
		if ioErr != nil {
			return fail("EHLO")
		}
		if !ok {
			// Some older mail servers don't understand EHLO at all — a
			// real client falls back to the original HELO rather than
			// giving up. A 4xx (rather than 5xx) EHLO rejection is a
			// different kind of "no" and isn't worth retrying.
			if result.Steps[len(result.Steps)-1].Code >= 500 {
				ok2, ioErr2 := runStep("HELO " + sess.heloName)
				if ioErr2 != nil {
					return fail("HELO")
				}
				if !ok2 {
					return fail("HELO")
				}
			} else {
				return fail("EHLO")
			}
		}
		sess.stage = stageAUTH
		result.Stage = stageAUTH
		sess.lastActivity = time.Now()
		return result, nil

	case stageAUTH:
		if req.Action == "SKIP_AUTH" {
			sess.stage = stageMailFrom
			result.Stage = stageMailFrom
			sess.lastActivity = time.Now()
			return result, nil
		}
		username, password, authErr := validateAuthCredentials(req.Username, req.Password)
		if authErr != nil {
			return SessionStepResult{}, authErr
		}
		if username == "" {
			sess.stage = stageMailFrom
			result.Stage = stageMailFrom
			sess.lastActivity = time.Now()
			return result, nil
		}
		if ok, ioErr := runStep("AUTH LOGIN"); ioErr != nil {
			return fail("AUTH LOGIN")
		} else if !ok {
			return fail("AUTH LOGIN")
		}
		if ok, ioErr := runStepDisplay(base64.StdEncoding.EncodeToString([]byte(username)), "(username, base64-encoded — not shown)"); ioErr != nil {
			return fail("AUTH LOGIN")
		} else if !ok {
			return fail("AUTH LOGIN")
		}
		if ok, ioErr := runStepDisplay(base64.StdEncoding.EncodeToString([]byte(password)), "(password, base64-encoded — not shown)"); ioErr != nil {
			return fail("AUTH LOGIN")
		} else if !ok {
			return fail("AUTH LOGIN")
		}
		sess.stage = stageMailFrom
		result.Stage = stageMailFrom
		sess.lastActivity = time.Now()
		return result, nil

	case stageMailFrom:
		from, valErr := validateEmail(req.From)
		if valErr != nil {
			return SessionStepResult{}, valErr
		}
		ok, ioErr := runStep("MAIL FROM:<" + from + ">")
		if ioErr != nil {
			return fail("MAIL FROM")
		}
		if !ok {
			return fail("MAIL FROM")
		}
		sess.from = from
		sess.stage = stageRcptTo
		result.Stage = stageRcptTo
		sess.lastActivity = time.Now()
		return result, nil

	case stageRcptTo:
		to, valErr := validateEmail(req.To)
		if valErr != nil {
			return SessionStepResult{}, valErr
		}
		ok, ioErr := runStep("RCPT TO:<" + to + ">")
		if ioErr != nil {
			return fail("RCPT TO")
		}
		if !ok {
			return fail("RCPT TO")
		}
		sess.to = to
		sess.stage = stageData
		result.Stage = stageData
		sess.lastActivity = time.Now()
		return result, nil

	case stageData:
		if ok, ioErr := runStep("DATA"); ioErr != nil {
			return fail("DATA")
		} else if !ok {
			return fail("DATA")
		}

		message := buildMessage(sess.from, sess.to, req.Subject, req.Body)
		if err := sess.conn.SetDeadline(time.Now().Add(smtpStepTimeout)); err != nil {
			result.Steps = append(result.Steps, MailStep{Command: message, Response: err.Error()})
			return fail("DATA")
		}
		// The lone ".\r\n" here is the terminator, not part of the
		// message — it's what tells the server "that's the whole body,
		// go ahead and queue it" (RFC 5321 §4.1.1.4).
		if _, err := sess.conn.Write([]byte(message + "\r\n.\r\n")); err != nil {
			result.Steps = append(result.Steps, MailStep{Command: message, Response: err.Error()})
			return fail("DATA")
		}
		code, text, err := readSMTPReply(sess.reader)
		if err != nil {
			result.Steps = append(result.Steps, MailStep{Command: message, Response: err.Error()})
			return fail("DATA")
		}
		result.Steps = append(result.Steps, MailStep{Command: message, Response: text, Code: code})
		if code >= 400 {
			return fail("DATA")
		}

		// QUIT is best-effort and not a separate confirmed step — the
		// message is already queued by the server at this point, so a
		// dropped connection during QUIT doesn't undo the send, it just
		// means the transcript ends without a "221 Bye" line.
		if quitStep, quitErr := smtpExchange(sess.conn, sess.reader, "QUIT"); quitErr == nil {
			result.Steps = append(result.Steps, quitStep)
		}
		result.Success = true
		result.Done = true
		result.Stage = ""
		sess.close()
		s.drop(req.SessionID)
		return result, nil

	default:
		return SessionStepResult{}, subnet.CodeError{Code: "INVALID_STAGE", Err: errors.New("session has no pending stage")}
	}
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
