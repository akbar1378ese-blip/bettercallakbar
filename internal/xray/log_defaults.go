package xray

import (
	"encoding/json"
	"path"
	"strings"
)

const (
	DefaultXrayLogAccess = "none"
	DefaultXrayLogLevel  = "warning"
)

func findLogKeyFold(m map[string]any, target string) (string, any, bool) {
	for k, v := range m {
		if strings.EqualFold(k, target) {
			return k, v, true
		}
	}
	return target, nil, false
}

func isLegacyDefaultAccessValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	lower := strings.ToLower(trimmed)
	if lower == "stdout" || lower == "stderr" {
		return true
	}
	base := strings.ToLower(path.Base(strings.ReplaceAll(trimmed, "\\", "/")))
	return base == "access.log"
}

func isNoisyXrayLogLevel(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "info", "debug":
		return true
	}
	return false
}

/*
HardenXrayLogTemplate rewrites legacy noisy log defaults in a stored Xray

	config template: empty/default/legacy access logs become "none" and
	info/debug/empty log levels become "warning". Custom access paths and
	explicit warning/error/none levels are left intact.
*/
func HardenXrayLogTemplate(raw string) (string, bool, error) {
	if strings.TrimSpace(raw) == "" {
		return raw, false, nil
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return raw, false, err
	}
	logVal, ok := cfg["log"]
	if !ok {
		return raw, false, nil
	}
	logMap, ok := logVal.(map[string]any)
	if !ok || logMap == nil {
		return raw, false, nil
	}
	changed := false
	accessKey, accessVal, hasAccess := findLogKeyFold(logMap, "access")
	access, _ := accessVal.(string)
	if !hasAccess || isLegacyDefaultAccessValue(access) {
		if !hasAccess || access != DefaultXrayLogAccess {
			logMap[accessKey] = DefaultXrayLogAccess
			changed = true
		}
	} else if strings.EqualFold(strings.TrimSpace(access), DefaultXrayLogAccess) && access != DefaultXrayLogAccess {
		logMap[accessKey] = DefaultXrayLogAccess
		changed = true
	}
	levelKey, levelVal, hasLevel := findLogKeyFold(logMap, "loglevel")
	level, _ := levelVal.(string)
	if !hasLevel || isNoisyXrayLogLevel(level) {
		if !hasLevel || level != DefaultXrayLogLevel {
			logMap[levelKey] = DefaultXrayLogLevel
			changed = true
		}
	}
	if !changed {
		return raw, false, nil
	}
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return raw, false, err
	}
	return string(out), true, nil
}
