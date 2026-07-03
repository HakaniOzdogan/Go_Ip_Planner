//go:build windows

package service

import (
	"errors"
	"syscall"
)

const wsaeConnRefused = syscall.Errno(10061)

func isConnectionRefused(err error) bool {
	return errors.Is(err, wsaeConnRefused)
}
