package openvpn

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestStaticIPForIndex(t *testing.T) {
	tests := []struct {
		name    string
		network string
		mask    string
		index   int
		want    string
	}{
		{name: "first host", network: "10.8.0.0", mask: "255.255.255.0", index: 0, want: "10.8.0.2"},
		{name: "second host", network: "10.8.0.0", mask: "255.255.255.0", index: 1, want: "10.8.0.3"},
		{name: "out of range", network: "10.8.0.0", mask: "255.255.255.252", index: 5, want: ""},
		{name: "invalid network", network: "not-an-ip", mask: "255.255.255.0", index: 0, want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := StaticIPForIndex(tc.network, tc.mask, tc.index); got != tc.want {
				t.Fatalf("StaticIPForIndex(%q, %q, %d) = %q, want %q", tc.network, tc.mask, tc.index, got, tc.want)
			}
		})
	}
}

func TestInstanceFromInbound(t *testing.T) {
	ib := &model.Inbound{
		Id:       7,
		Tag:      "ovpn",
		Listen:   "0.0.0.0",
		Port:     1194,
		Protocol: model.OpenVPN,
		Settings: `{
			"ovpnProtocol": "tcp",
			"cipher": "AES-128-GCM",
			"auth": "SHA1",
			"dns": "9.9.9.9",
			"network": "10.9.0.0",
			"mask": "255.255.255.0",
			"mtu": 1400,
			"redirectGateway": true,
			"egressInterface": "xray0",
			"clients": [
				{"email": "b@example.com", "password": "pw2", "enable": true, "totalGB": 2048, "expiryTime": 1700000000000},
				{"email": "a@example.com", "password": "pw1", "enable": true},
				{"email": "disabled@example.com", "password": "pw3", "enable": false},
				{"email": "nopass@example.com", "password": "", "enable": true}
			]
		}`,
	}
	inst, ok := InstanceFromInbound(ib)
	if !ok {
		t.Fatal("InstanceFromInbound returned false for valid inbound")
	}
	if inst.Proto != "tcp" {
		t.Fatalf("Proto = %q, want tcp", inst.Proto)
	}
	if inst.Cipher != "AES-128-GCM" || inst.AuthAlg != "SHA1" {
		t.Fatalf("cipher/auth = %q/%q", inst.Cipher, inst.AuthAlg)
	}
	if inst.MTU != 1400 || !inst.RedirectGateway {
		t.Fatalf("mtu/redirect = %d/%v", inst.MTU, inst.RedirectGateway)
	}
	if inst.EgressInterface != "xray0" {
		t.Fatalf("egress = %q, want xray0", inst.EgressInterface)
	}
	if len(inst.Accounts) != 2 {
		t.Fatalf("accounts = %d, want 2", len(inst.Accounts))
	}
	if inst.Accounts[0].Email != "a@example.com" || inst.Accounts[0].Password != "pw1" {
		t.Fatalf("first account = %+v", inst.Accounts[0])
	}
	if inst.Accounts[0].StaticIP != "10.9.0.2" {
		t.Fatalf("first static ip = %q, want 10.9.0.2", inst.Accounts[0].StaticIP)
	}
	if inst.Accounts[1].StaticIP != "10.9.0.3" {
		t.Fatalf("second static ip = %q, want 10.9.0.3", inst.Accounts[1].StaticIP)
	}
	if inst.Accounts[1].QuotaBytes != 2048 {
		t.Fatalf("quota = %d, want 2048", inst.Accounts[1].QuotaBytes)
	}
	if inst.Accounts[1].ExpiresUnix != 1700000000 {
		t.Fatalf("expiry = %d, want 1700000000", inst.Accounts[1].ExpiresUnix)
	}
}

func TestInstanceFromInboundRejectsOtherProtocols(t *testing.T) {
	ib := &model.Inbound{Protocol: model.VLESS, Settings: `{}`}
	if _, ok := InstanceFromInbound(ib); ok {
		t.Fatal("InstanceFromInbound accepted a non-openvpn inbound")
	}
}

func TestCanonicalUsernameSanitizes(t *testing.T) {
	if got := CanonicalUsername(" user name/one "); got != "user_name_one" {
		t.Fatalf("CanonicalUsername = %q", got)
	}
}
