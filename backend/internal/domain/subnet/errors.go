package subnet

import "errors"

var (
	ErrInvalidIP            = errors.New("invalid ipv4 address")
	ErrInvalidMask          = errors.New("invalid netmask")
	ErrInvalidSecondaryMask = errors.New("invalid secondary netmask")
	ErrNonContiguousMask    = errors.New("non-contiguous netmask")
	ErrSubnetLimitExceeded  = errors.New("subnet limit exceeded")
	ErrUnsupportedIPVersion = errors.New("unsupported ip version")
	ErrInvalidRequiredHosts = errors.New("required hosts must be greater than zero")
	ErrBaseNetworkTooSmall  = errors.New("suggested subnet does not fit base network")
	ErrNetworkTooLarge      = errors.New("network is too large to scan")
	ErrInvalidTarget        = errors.New("invalid scan target")
)

type CodeError struct {
	Code string
	Err  error
}

func (e CodeError) Error() string {
	return e.Err.Error()
}

func (e CodeError) Unwrap() error {
	return e.Err
}

func code(code string, err error) error {
	return CodeError{Code: code, Err: err}
}
