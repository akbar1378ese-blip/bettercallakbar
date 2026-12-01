package openvpn

import (
	"errors"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

var ErrNoAccount = errors.New("openvpn: no active account for client")

func AccountForEmail(ib *model.Inbound, email string) (Account, bool) {
	inst, ok := InstanceFromInbound(ib)
	if !ok {
		return Account{}, false
	}
	target := CanonicalUsername(email)
	for _, account := range inst.Accounts {
		if account.Email == target {
			return account, true
		}
	}
	return Account{}, false
}

func ClientConfigForInbound(ib *model.Inbound, host string) (string, error) {
	return ClientConfigForUser(ib, host, "", "")
}

func ClientConfigForUser(ib *model.Inbound, host, username, password string) (string, error) {
	inst, ok := InstanceFromInbound(ib)
	if !ok {
		return "", ErrNoAccount
	}
	pki, err := ensurePKI(pkiDir())
	if err != nil {
		return "", err
	}
	return RenderClientConfigForUser(inst, pki, host, username, password), nil
}

func ServerEndpoint(ib *model.Inbound) (string, int, string) {
	inst, ok := InstanceFromInbound(ib)
	if !ok {
		return "", ib.Port, defaultProto
	}
	return inst.Network, inst.Port, inst.Proto
}
