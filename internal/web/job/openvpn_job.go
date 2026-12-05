package job

import (
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/openvpn"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/web/websocket"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

type OpenvpnJob struct {
	inboundService service.InboundService
}

func NewOpenvpnJob() *OpenvpnJob {
	return new(OpenvpnJob)
}

func (j *OpenvpnJob) Run() {
	// Ensure built-in TUN egress inbound exists (factory default for OpenVPN egress routing).
	j.inboundService.EnsureOpenvpnEgressTunInbound()

	desired, err := j.inboundService.DesiredOpenvpnInstances()
	if err != nil {
		logger.Warning("openvpn job: get desired instances failed:", err)
		return
	}

	activeTags := make([]string, 0, len(desired))
	for _, inst := range desired {
		activeTags = append(activeTags, inst.Tag)
	}

	mgr := openvpn.GetManager()
	mgr.Reconcile(desired)

	// Track which accounts were desired before traffic accounting, so any
	// account disabled by the write step can be kicked on reconnect.
	beforeEmails := make(map[string]struct{}, 64)
	for _, inst := range desired {
		for _, account := range inst.Accounts {
			beforeEmails[account.Email] = struct{}{}
		}
	}

	deltas, onlineEmails := mgr.CollectTraffic()

	clientTraffics := make([]*xray.ClientTraffic, 0, len(deltas))
	inboundUp := make(map[string]int64)
	inboundDown := make(map[string]int64)
	for _, delta := range deltas {
		clientTraffics = append(clientTraffics, &xray.ClientTraffic{
			Email: delta.Email,
			Up:    delta.Up,
			Down:  delta.Down,
		})
		inboundUp[delta.Tag] += delta.Up
		inboundDown[delta.Tag] += delta.Down
	}

	traffics := make([]*xray.Traffic, 0, len(inboundUp))
	for tag, up := range inboundUp {
		traffics = append(traffics, &xray.Traffic{
			IsInbound: true,
			Tag:       tag,
			Up:        up,
			Down:      inboundDown[tag],
		})
	}

	clientsDisabled := false
	if len(traffics) > 0 || len(clientTraffics) > 0 {
		_, disabled, err := j.inboundService.AddTraffic(traffics, clientTraffics)
		if err != nil {
			logger.Warning("openvpn job: add traffic failed:", err)
		} else {
			clientsDisabled = disabled
		}
	}

	if clientsDisabled {
		// Reconcile again to drop disabled accounts from users.json, then
		// kick any previously-desired account that is no longer enabled.
		refreshed, rErr := j.inboundService.DesiredOpenvpnInstances()
		if rErr == nil {
			nowDesired := make(map[string]struct{}, 64)
			for _, inst := range refreshed {
				for _, account := range inst.Accounts {
					nowDesired[account.Email] = struct{}{}
				}
			}
			for email := range beforeEmails {
				if _, ok := nowDesired[email]; ok {
					continue
				}
				mgr.KickUser(email)
			}
			mgr.Reconcile(refreshed)
		}
	}

	beforePresence := j.inboundService.GetOnlineClients()
	changed := j.inboundService.RefreshAuxiliaryOnlineClients(onlineEmails, activeTags)
	broadcastPresenceTransition(
		beforePresence,
		changed,
		j.inboundService.GetOnlineClients,
		websocket.HasClients,
		websocket.BroadcastPresence,
	)
}
