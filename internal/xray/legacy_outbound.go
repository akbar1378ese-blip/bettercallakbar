package xray

import (
	"encoding/json"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/util/json_util"
)

var legacyNestedOutboundKeys = map[string]string{
	"shadowsocks": "servers",
	"trojan":      "servers",
	"socks":       "servers",
	"http":        "servers",
	"vmess":       "vnext",
	"vless":       "vnext",
}

/* NormalizeLegacyOutboundObject lifts xray-core's removed nested server lists into flat settings. */
func NormalizeLegacyOutboundObject(ob map[string]any) bool {
	protocol, _ := ob["protocol"].(string)
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	legacyKey, supported := legacyNestedOutboundKeys[protocol]
	if !supported {
		return false
	}
	settings, ok := ob["settings"].(map[string]any)
	if !ok {
		return false
	}
	rawServers, hasLegacy := settings[legacyKey]
	if !hasLegacy {
		return false
	}
	delete(settings, legacyKey)

	var entries []any
	switch v := rawServers.(type) {
	case []any:
		entries = v
	case map[string]any:
		entries = []any{v}
	}
	if len(entries) > 0 {
		first, ok := entries[0].(map[string]any)
		if ok {
			for key, value := range first {
				if key == "users" {
					if users, ok := value.([]any); ok && len(users) > 0 {
						if user, ok := users[0].(map[string]any); ok {
							switch protocol {
							case "socks", "http":
								if _, exists := settings["user"]; !exists {
									if v, ok := user["user"]; ok {
										settings["user"] = v
									}
								}
								if _, exists := settings["pass"]; !exists {
									if v, ok := user["pass"]; ok {
										settings["pass"] = v
									}
								}
							case "vmess", "vless":
								for userKey, userValue := range user {
									if _, exists := settings[userKey]; !exists {
										settings[userKey] = userValue
									}
								}
							}
						}
					}
					continue
				}
				if _, exists := settings[key]; !exists {
					settings[key] = value
				}
			}
		}
	}
	return true
}

/* NormalizeLegacyOutbound rewrites a single outbound JSON object when it uses a removed nested server list. */
func NormalizeLegacyOutbound(outbound []byte) []byte {
	var ob map[string]any
	if err := json.Unmarshal(outbound, &ob); err != nil {
		return outbound
	}
	if !NormalizeLegacyOutboundObject(ob) {
		return outbound
	}
	if rewritten, err := json.Marshal(ob); err == nil {
		return rewritten
	}
	return outbound
}

/* NormalizeLegacyOutboundConfigs rewrites every outbound in a raw outbounds array. */
func NormalizeLegacyOutboundConfigs(raw json_util.RawMessage) json_util.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var outbounds []map[string]any
	if err := json.Unmarshal(raw, &outbounds); err != nil {
		return raw
	}
	changed := false
	for _, ob := range outbounds {
		if NormalizeLegacyOutboundObject(ob) {
			changed = true
		}
	}
	if !changed {
		return raw
	}
	if rewritten, err := json.Marshal(outbounds); err == nil {
		return rewritten
	}
	return raw
}

/* NormalizeLegacyOutboundConfig rewrites the outbounds section of a complete Xray config JSON string. */
func NormalizeLegacyOutboundConfig(raw string) (string, bool) {
	if strings.TrimSpace(raw) == "" {
		return raw, false
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return raw, false
	}
	outbounds, ok := cfg["outbounds"].([]any)
	if !ok {
		return raw, false
	}
	changed := false
	for _, item := range outbounds {
		ob, ok := item.(map[string]any)
		if ok && NormalizeLegacyOutboundObject(ob) {
			changed = true
		}
	}
	if !changed {
		return raw, false
	}
	rewritten, err := json.Marshal(cfg)
	if err != nil {
		return raw, false
	}
	return string(rewritten), true
}
