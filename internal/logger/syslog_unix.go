//go:build !windows && !plan9

package logger

import (
	"log/syslog"

	"github.com/op/go-logging"
)

/*
newSyslogBackend uses the daemon facility so panel messages never land in

	kern.log. The explicit x-ui tag keeps `x-ui[pid]` matching in log tools.
*/
func newSyslogBackend() (logging.Backend, error) {
	backend, err := logging.NewSyslogBackendPriority("x-ui", syslog.LOG_DAEMON|syslog.LOG_INFO)
	if err != nil {
		return nil, err
	}
	return backend, nil
}
