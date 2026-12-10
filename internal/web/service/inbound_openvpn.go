package service

import (
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/openvpn"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func (s *InboundService) openvpnSiblings(id int) []*model.Inbound {
	var inbounds []*model.Inbound
	err := database.GetDB().Model(model.Inbound{}).
		Where("protocol = ? AND node_id IS NULL AND id <> ?", model.OpenVPN, id).
		Find(&inbounds).Error
	if err != nil {
		return nil
	}
	return inbounds
}

func (s *InboundService) DesiredOpenvpnInstances() ([]openvpn.Instance, error) {
	db := database.GetDB()
	var inbounds []*model.Inbound
	err := db.Model(model.Inbound{}).
		Where("protocol = ? AND enable = ? AND node_id IS NULL", model.OpenVPN, true).
		Find(&inbounds).Error
	if err != nil {
		return nil, err
	}
	if len(inbounds) == 0 {
		return nil, nil
	}

	ids := make([]int, 0, len(inbounds))
	for _, ib := range inbounds {
		ids = append(ids, ib.Id)
	}
	var disabledRows []xray.ClientTraffic
	err = db.Model(xray.ClientTraffic{}).
		Where("inbound_id IN ? AND enable = ?", ids, false).
		Select("inbound_id", "email").
		Find(&disabledRows).Error
	if err != nil {
		return nil, err
	}
	disabled := make(map[int]map[string]struct{}, len(disabledRows))
	for _, row := range disabledRows {
		if disabled[row.InboundId] == nil {
			disabled[row.InboundId] = map[string]struct{}{}
		}
		disabled[row.InboundId][row.Email] = struct{}{}
	}

	instances := make([]openvpn.Instance, 0, len(inbounds))
	for _, ib := range inbounds {
		inst, ok := openvpn.InstanceFromInbound(ib)
		if !ok {
			continue
		}
		if off := disabled[ib.Id]; len(off) > 0 {
			kept := make([]openvpn.Account, 0, len(inst.Accounts))
			for _, account := range inst.Accounts {
				if _, skip := off[account.Email]; !skip {
					kept = append(kept, account)
				}
			}
			inst.Accounts = kept
		}
		if len(inst.Accounts) == 0 {
			continue
		}
		instances = append(instances, inst)
	}
	return instances, nil
}

func (s *InboundService) applyLocalOpenvpn(inboundId int) {
	inbound, err := s.GetInbound(inboundId)
	if err != nil || inbound == nil || inbound.Protocol != model.OpenVPN || inbound.NodeID != nil {
		return
	}
	inst, ok := openvpn.InstanceFromInbound(inbound)
	if !ok {
		openvpn.GetManager().Remove(inboundId)
		return
	}
	if err := openvpn.GetManager().Ensure(inst); err != nil {
		logger.Debug("openvpn: immediate apply failed for inbound", inboundId, ":", err)
	}
}

func (s *InboundService) localOpenvpnInboundIdForEmail(email string) (int, bool) {
	db := database.GetDB()
	var inbounds []*model.Inbound
	if err := db.Model(model.Inbound{}).
		Where("protocol = ? AND node_id IS NULL", model.OpenVPN).
		Find(&inbounds).Error; err != nil {
		return 0, false
	}
	for _, ib := range inbounds {
		inst, ok := openvpn.InstanceFromInbound(ib)
		if !ok {
			continue
		}
		for _, account := range inst.Accounts {
			if account.Email == email {
				return ib.Id, true
			}
		}
	}
	return 0, false
}

func (s *InboundService) KickOpenvpnClient(email string) {
	openvpn.GetManager().KickUser(email)
	if id, ok := s.localOpenvpnInboundIdForEmail(email); ok {
		s.applyLocalOpenvpn(id)
	}
}

func (s *InboundService) ApplyOpenvpnInbound(inboundId int) {
	s.applyLocalOpenvpn(inboundId)
}

func (s *InboundService) DesiredOpenvpnAccountEmails() map[string]int {
	out := map[string]int{}
	desired, err := s.DesiredOpenvpnInstances()
	if err != nil {
		return out
	}
	for _, inst := range desired {
		for _, account := range inst.Accounts {
			out[account.Email] = inst.Id
		}
	}
	return out
}

const (
	OpenvpnEgressTunTag  = "tun-ovpn-egress"
	OpenvpnEgressTunName = openvpn.ManagedEgressTunName
)

// EnsureOpenvpnEgressTunInbound creates a built-in Xray TUN inbound used as the
// default egress path for OpenVPN clients. Users can route this TUN via Xray
// routing/outbounds to a foreign exit without touching OpenVPN settings.
func (s *InboundService) EnsureOpenvpnEgressTunInbound() {
	db := database.GetDB()
	var count int64
	db.Model(model.Inbound{}).Where("protocol = ? AND tag = ?", model.Protocol("tun"), OpenvpnEgressTunTag).Count(&count)
	if count > 0 {
		return
	}
	settings := `{"name":"` + OpenvpnEgressTunName + `","mtu":1500,"gateway":[],"dns":[],"userLevel":0,"autoSystemRoutingTable":[],"autoOutboundsInterface":"auto"}`
	inbound := &model.Inbound{
		UserId:         1,
		Enable:         true,
		Protocol:       model.Protocol("tun"),
		Tag:            OpenvpnEgressTunTag,
		Port:           0,
		Listen:         "",
		Remark:         "openvpn-egress",
		Settings:       settings,
		StreamSettings: "{}",
		Sniffing:       "{}",
	}
	if err := db.Create(inbound).Error; err != nil {
		logger.Warning("openvpn: ensure built-in tun inbound failed:", err)
		return
	}
	logger.Info("openvpn: ensured built-in tun inbound", OpenvpnEgressTunTag, OpenvpnEgressTunName)
}
