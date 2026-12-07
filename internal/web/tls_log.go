package web

import (
	"log"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

const (
	tlsErrorReportInterval = time.Minute
	tlsErrorReportMinimum  = 10
)

type tlsErrorLogWriter struct {
	mu         sync.Mutex
	suppressed int
	lastReport time.Time
}

func (w *tlsErrorLogWriter) Write(p []byte) (int, error) {
	message := strings.TrimSpace(string(p))
	if !strings.Contains(message, "TLS handshake error") {
		if message != "" {
			logger.Warning(message)
		}
		return len(p), nil
	}

	w.mu.Lock()
	w.suppressed++
	now := time.Now()
	if now.Sub(w.lastReport) < tlsErrorReportInterval {
		w.mu.Unlock()
		return len(p), nil
	}
	count := w.suppressed
	w.suppressed = 0
	w.lastReport = now
	w.mu.Unlock()

	if count >= tlsErrorReportMinimum {
		logger.Info("suppressed", count, "TLS handshake errors in the last minute")
	}
	return len(p), nil
}

func newTLSErrorLogger() *log.Logger {
	return log.New(&tlsErrorLogWriter{lastReport: time.Now()}, "", 0)
}
