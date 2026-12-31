//go:build windows || plan9

package logger

import (
	"errors"

	"github.com/op/go-logging"
)

func newSyslogBackend() (logging.Backend, error) {
	return nil, errors.New("syslog not supported on this platform")
}
