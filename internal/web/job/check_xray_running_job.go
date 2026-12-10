// Package job provides background job implementations for the 3x-ui web panel,
// including traffic monitoring, system checks, and periodic maintenance tasks.
package job

import (
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/eventbus"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// EventBus is set from web layer to publish events.
var EventBus *eventbus.Bus

const (
	// The health job ticks every second. Probing the gRPC API on every tick
	// would be wasteful, so sample it once per interval; three consecutive
	// failures then recover a wedged core in roughly half a minute.
	xrayAPIProbeIntervalTicks = 10
	xrayAPIFailureThreshold   = 3
	xrayAPIRecoveryCooldown   = 5 * time.Minute
)

// CheckXrayRunningJob monitors Xray process health and restarts it if it crashes.
type CheckXrayRunningJob struct {
	xrayService     service.XrayService
	checkTime       int
	probeTick       int
	apiFailures     int
	lastAPIRecovery time.Time
}

// NewCheckXrayRunningJob creates a new Xray health check job instance.
func NewCheckXrayRunningJob() *CheckXrayRunningJob {
	return new(CheckXrayRunningJob)
}

// Run checks if Xray has crashed and restarts it after confirming it's down for 2 consecutive checks.
func (j *CheckXrayRunningJob) Run() {
	if j.xrayService.DidXrayCrash() {
		j.apiFailures = 0
		j.checkTime++
		// only restart if it's down 2 times in a row
		if j.checkTime > 1 {
			err := j.xrayService.RestartXray(false)
			j.checkTime = 0
			if err != nil {
				logger.Error("Restart xray failed:", err)
			}
		}
		return
	}

	j.checkTime = 0
	j.probeTick++
	if j.probeTick%xrayAPIProbeIntervalTicks != 0 {
		return
	}
	if !j.lastAPIRecovery.IsZero() && time.Since(j.lastAPIRecovery) < xrayAPIRecoveryCooldown {
		return
	}

	if err := j.xrayService.CheckXrayAPIResponsive(); err != nil {
		j.apiFailures++
		logger.Warningf("xray API health probe failed (%d/%d): %v", j.apiFailures, xrayAPIFailureThreshold, err)
		if j.apiFailures < xrayAPIFailureThreshold {
			return
		}
		j.apiFailures = 0
		j.lastAPIRecovery = time.Now()
		logger.Warning("xray process is alive but its API is not answering; restarting xray")
		if restartErr := j.xrayService.RestartXray(true); restartErr != nil {
			logger.Error("Restart xray after API health failure failed:", restartErr)
		}
		return
	}

	j.apiFailures = 0
}
