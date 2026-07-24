package service

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

// receiverIdleTimeout bounds how long a single connection may sit idle
// between commands — without it, a sender that opens a connection and
// never sends anything (accidental or otherwise) would hold a goroutine
// and a socket open forever.
const receiverIdleTimeout = 2 * time.Minute

type MailReceiverRequest struct {
	Port int `json:"port"`
}

// ReceivedMail is one complete message accepted over a connection: the
// envelope (From/To, as declared by MAIL FROM/RCPT TO) plus the raw,
// dot-unstuffed body exactly as the sender transmitted it.
type ReceivedMail struct {
	ID         string   `json:"id"`
	RemoteAddr string   `json:"remoteAddr"`
	From       string   `json:"from"`
	To         []string `json:"to"`
	Subject    string   `json:"subject,omitempty"`
	Raw        string   `json:"raw"`
	ReceivedAt string   `json:"receivedAt"`
}

// MailReceiverEvent is one line of the live stream a listening session
// produces. Line reuses MailStep (already defined in smtp_service.go) in
// the opposite direction from how the sender uses it: here Command is
// what the remote peer sent us, Response/Code is what we replied — same
// shape, same "one exchange" idea, just the two sides swapped.
type MailReceiverEvent struct {
	Type         string        `json:"type"` // "started" | "connection" | "line" | "message" | "stopped" | "error"
	ConnectionID string        `json:"connectionId,omitempty"`
	RemoteAddr   string        `json:"remoteAddr,omitempty"`
	Line         *MailStep     `json:"line,omitempty"`
	Mail         *ReceivedMail `json:"mail,omitempty"`
	Code         string        `json:"code,omitempty"`
	Message      string        `json:"message,omitempty"`
}

type MailReceiverService struct{}

func NewMailReceiverService() *MailReceiverService {
	return &MailReceiverService{}
}

// LocalAddressInfo tells the caller what to hand out to someone who should
// send mail to this machine's receiver — best-effort: on any error, an
// empty slice is returned rather than failing, since the receiver still
// works perfectly well without this being known.
type LocalAddressInfo struct {
	Hostname  string   `json:"hostname"`
	Addresses []string `json:"addresses"`
}

// LocalAddressInfo lists every non-loopback IPv4 address this machine
// currently has, plus its hostname. Loopback and IPv6 are skipped: this
// project's addresses (validateHost, dnsResolvers, ...) are IPv4-first
// throughout, and "127.0.0.1" isn't a useful answer to "what address do I
// give someone to reach me".
func (s *MailReceiverService) LocalAddressInfo() LocalAddressInfo {
	hostname, _ := os.Hostname()
	info := LocalAddressInfo{Hostname: hostname, Addresses: []string{}}

	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return info
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() {
			continue
		}
		if ip4 := ipNet.IP.To4(); ip4 != nil {
			info.Addresses = append(info.Addresses, ip4.String())
		}
	}
	return info
}

// Listen opens a raw TCP listener on the requested port and accepts
// connections until ctx is cancelled (the client closing its EventSource
// connection, the same lifecycle Packet Capture's StartCaptureStream
// uses). Every accepted connection is handled concurrently in its own
// goroutine — nothing here relays or forwards mail anywhere, it only
// stores what it received in memory for the caller to display, so this
// can't be abused as an open relay even if left open.
func (s *MailReceiverService) Listen(ctx context.Context, req MailReceiverRequest, events chan<- MailReceiverEvent) error {
	port, err := validatePort(req.Port)
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", net.JoinHostPort("", strconv.Itoa(port)))
	if err != nil {
		return subnet.CodeError{Code: "LISTEN_FAILED", Err: err}
	}

	var connsMu sync.Mutex
	activeConns := make(map[string]net.Conn)

	// Stopping is "close everything now", not "wait for connections to
	// finish on their own" — a user clicking Stop expects the listener
	// and every in-flight sender to actually hang up immediately.
	go func() {
		<-ctx.Done()
		_ = listener.Close()
		connsMu.Lock()
		for _, c := range activeConns {
			_ = c.Close()
		}
		connsMu.Unlock()
	}()

	events <- MailReceiverEvent{Type: "started"}

	var wg sync.WaitGroup
	connCounter := 0
	for {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			select {
			case <-ctx.Done():
				wg.Wait()
				events <- MailReceiverEvent{Type: "stopped"}
				return nil
			default:
				wg.Wait()
				return subnet.CodeError{Code: "LISTEN_FAILED", Err: acceptErr}
			}
		}

		connCounter++
		connID := fmt.Sprintf("c%d", connCounter)
		connsMu.Lock()
		activeConns[connID] = conn
		connsMu.Unlock()

		wg.Add(1)
		go func(c net.Conn, id string) {
			defer wg.Done()
			defer func() {
				connsMu.Lock()
				delete(activeConns, id)
				connsMu.Unlock()
			}()
			handleIncomingMail(c, id, events)
		}(conn, connID)
	}
}

// readCommandLine reads one plain SMTP command line — the inverse of
// readSMTPReply in smtp_service.go: a command has no leading response
// code, it's just the literal line the peer sent ("EHLO client",
// "MAIL FROM:<a@b.com>", ...).
func readCommandLine(reader *bufio.Reader) (string, error) {
	raw, err := reader.ReadString('\n')
	line := strings.TrimRight(raw, "\r\n")
	if line == "" && err != nil {
		return "", err
	}
	return line, nil
}

// handleIncomingMail plays the server side of a plaintext SMTP
// conversation by hand for exactly one connection — greeting, then a
// command loop, until QUIT or the peer disconnects. No STARTTLS, no AUTH:
// this mirrors the sender's own scope limits, and since a test receiver's
// only job is to show you what arrived, requiring auth to submit would
// just get in the way of testing against yourself.
func handleIncomingMail(conn net.Conn, connID string, events chan<- MailReceiverEvent) {
	defer conn.Close()

	events <- MailReceiverEvent{Type: "connection", ConnectionID: connID, RemoteAddr: conn.RemoteAddr().String()}

	reader := bufio.NewReaderSize(conn, smtpMaxLineLen)

	emit := func(command, response string, code int) {
		events <- MailReceiverEvent{ConnectionID: connID, Type: "line", Line: &MailStep{Command: command, Response: response, Code: code}}
	}

	reply := func(command string, code int, response string) bool {
		_ = conn.SetDeadline(time.Now().Add(receiverIdleTimeout))
		if _, err := conn.Write([]byte(strconv.Itoa(code) + " " + response + "\r\n")); err != nil {
			return false
		}
		emit(command, response, code)
		return true
	}

	if !reply("", 220, "mail-receiver-panel ESMTP ready") {
		return
	}

	var from string
	var to []string

	for {
		_ = conn.SetDeadline(time.Now().Add(receiverIdleTimeout))
		line, err := readCommandLine(reader)
		if err != nil {
			return
		}
		upper := strings.ToUpper(line)

		switch {
		case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
			if !reply(line, 250, "mail-receiver-panel Hello") {
				return
			}

		case strings.HasPrefix(upper, "MAIL FROM:"):
			from = extractAddress(line)
			if !reply(line, 250, "OK") {
				return
			}

		case strings.HasPrefix(upper, "RCPT TO:"):
			to = append(to, extractAddress(line))
			if !reply(line, 250, "OK") {
				return
			}

		case upper == "DATA":
			if !reply(line, 354, "Start mail input; end with <CRLF>.<CRLF>") {
				return
			}
			raw, dataErr := readDataLines(reader)
			if dataErr != nil {
				return
			}
			id := newMailID()
			mail := &ReceivedMail{
				ID:         id,
				RemoteAddr: conn.RemoteAddr().String(),
				From:       from,
				To:         append([]string(nil), to...),
				Subject:    extractSubject(raw),
				Raw:        raw,
				ReceivedAt: time.Now().Format(time.RFC3339),
			}
			events <- MailReceiverEvent{ConnectionID: connID, Type: "message", Mail: mail}
			if !reply("DATA", 250, "OK: queued as "+id) {
				return
			}
			// A connection can legitimately send more than one message —
			// the envelope resets after each DATA the same way a real
			// server's does, ready for the next MAIL FROM.
			from = ""
			to = nil

		case upper == "RSET":
			from = ""
			to = nil
			if !reply(line, 250, "OK") {
				return
			}

		case upper == "NOOP":
			if !reply(line, 250, "OK") {
				return
			}

		case upper == "QUIT":
			reply(line, 221, "Bye")
			return

		default:
			if !reply(line, 500, "Command not recognized") {
				return
			}
		}
	}
}

// extractAddress pulls the address out of "MAIL FROM:<a@b.com>" /
// "RCPT TO:<a@b.com>" — a best-effort read of whatever's between the
// angle brackets, not a full address-literal parser, matching this
// project's usual "good enough for real-world input" approach (see
// registrableDomain in whois_service.go).
func extractAddress(line string) string {
	start := strings.Index(line, "<")
	end := strings.LastIndex(line, ">")
	if start == -1 || end == -1 || end <= start {
		return ""
	}
	return strings.TrimSpace(line[start+1 : end])
}

// readDataLines reads the DATA body until a line that is exactly ".",
// undoing the dot-stuffing dotStuff (smtp_service.go) applies on the
// sending side: a line that starts with ".." had one "." stripped back
// off, since only a truly bare "." line marks the end of the message.
func readDataLines(reader *bufio.Reader) (string, error) {
	var lines []string
	for {
		raw, err := reader.ReadString('\n')
		line := strings.TrimRight(raw, "\r\n")
		if line == "." {
			return strings.Join(lines, "\r\n"), nil
		}
		if strings.HasPrefix(line, "..") {
			line = line[1:]
		}
		lines = append(lines, line)
		if err != nil {
			return "", err
		}
	}
}

// extractSubject does the same best-effort, line-by-line label scan
// parseWhoisFields (whois_service.go) uses for its raw text — there's no
// need for a full RFC 5322 header parser just to show a subject line in
// a list of received mail.
func extractSubject(raw string) string {
	for _, line := range strings.Split(raw, "\r\n") {
		if idx := strings.Index(strings.ToLower(line), "subject:"); idx == 0 {
			return strings.TrimSpace(line[len("subject:"):])
		}
	}
	return ""
}

func newMailID() string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}
