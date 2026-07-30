// Package agentbin embeds the pre-compiled remote scan agent
// (backend/cmd/remoteagent) so the main API server can deploy it onto an
// SSH-connected scan target at runtime without needing the Go toolchain to
// be present anywhere but the developer machine that built this binary.
//
// Rebuilding after a remoteagent change:
//
//	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" \
//	  -o internal/service/agentbin/remoteagent_linux_amd64 ./cmd/remoteagent
package agentbin

import _ "embed"

// LinuxAMD64 is the statically-linked remoteagent binary for linux/amd64 —
// by far the most common architecture for a rented Linux VM (Azure, AWS,
// Hetzner, DigitalOcean, ...), which is what this feature targets. A
// server that isn't Linux/amd64 (e.g. an ARM VM) simply fails to run it;
// the caller falls back to the portable bash script in that case (see
// remote_scan_ssh.go).
//
//go:embed remoteagent_linux_amd64
var LinuxAMD64 []byte
