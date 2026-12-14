package mtproto

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

type OfficialSponsorConfig struct {
	Enabled bool
	Port    int
	Secret  string
	Tag     string
}

func (c OfficialSponsorConfig) containerName(inboundID int) string {
	return fmt.Sprintf("xui-mtproto-sponsor-%d", inboundID)
}

func ClientSponsorContainerName(inboundID int, email string) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, email)
	if safe == "" {
		safe = "client"
	}
	return fmt.Sprintf("xui-mtproto-sponsor-%d-%s", inboundID, safe)
}

func (c OfficialSponsorConfig) valid() bool {
	return c.Enabled && c.Port > 0 && c.Port <= 65535 && len(c.Secret) == 32 && len(c.Tag) == 32
}

func ApplyOfficialSponsor(ctx context.Context, inboundID int, cfg OfficialSponsorConfig) error {
	name := cfg.containerName(inboundID)
	if !cfg.valid() {
		_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
		return nil
	}
	_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
	args := []string{
		"run", "-d",
		"--name", name,
		"--restart", "unless-stopped",
		"-p", fmt.Sprintf("%d:443", cfg.Port),
		"-e", "SECRET=" + cfg.Secret,
		"-e", "TAG=" + cfg.Tag,
		"telegrammessenger/proxy:latest",
	}
	cmd := exec.CommandContext(ctx, "docker", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker run failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	logger.Infof("mtproto official sponsor started for inbound %d on port %d", inboundID, cfg.Port)
	return nil
}

func StopOfficialSponsor(ctx context.Context, inboundID int) {
	name := OfficialSponsorConfig{}.containerName(inboundID)
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = exec.CommandContext(c, "docker", "rm", "-f", name).Run()
}

func normalizeOfficialSecret(secret string) string {
	s := strings.ToLower(strings.TrimSpace(secret))
	if len(s) == 32 {
		return s
	}
	// fake-tls ee/dd + 32hex + domainhex
	if len(s) >= 34 && (strings.HasPrefix(s, "ee") || strings.HasPrefix(s, "dd")) {
		mid := s[2:34]
		if len(mid) == 32 {
			return mid
		}
	}
	return s
}

type ClientSponsor struct {
	Email          string
	Secret         string
	AdTag          string
	SponsorEnabled bool
	SponsorPort    int
	Enabled        bool
}

func ApplyClientSponsors(ctx context.Context, inboundID int, clients []ClientSponsor) {
	desired := map[string]bool{}
	for _, c := range clients {
		name := ClientSponsorContainerName(inboundID, c.Email)
		secret := normalizeOfficialSecret(c.Secret)
		tag := strings.ToLower(strings.TrimSpace(c.AdTag))
		valid := c.SponsorEnabled && c.Enabled && c.SponsorPort > 0 && c.SponsorPort <= 65535 && len(secret) == 32 && len(tag) == 32
		if !valid {
			_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
			continue
		}
		desired[name] = true
		// recreate to apply latest secret/tag/port
		_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
		args := []string{
			"run", "-d",
			"--name", name,
			"--restart", "unless-stopped",
			"-p", fmt.Sprintf("%d:443", c.SponsorPort),
			"-e", "SECRET=" + secret,
			"-e", "TAG=" + tag,
			"telegrammessenger/proxy:latest",
		}
		cmd := exec.CommandContext(ctx, "docker", args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			logger.Warningf("mtproto official sponsor (client %s, inbound %d) failed: %v: %s", c.Email, inboundID, err, strings.TrimSpace(string(out)))
			continue
		}
		logger.Infof("mtproto official sponsor started for client %s inbound %d on port %d", c.Email, inboundID, c.SponsorPort)
	}

	// cleanup stale containers for this inbound (deleted/renamed clients)
	prefix := fmt.Sprintf("xui-mtproto-sponsor-%d-", inboundID)
	listCmd := exec.CommandContext(ctx, "docker", "ps", "-a", "--format", "{{.Names}}")
	out, err := listCmd.CombinedOutput()
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if name == "" || !strings.HasPrefix(name, prefix) {
			continue
		}
		if !desired[name] {
			_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
		}
	}
}

func OfficialSponsorFromSettings(settings string) OfficialSponsorConfig {
	var parsed struct {
		OfficialSponsor struct {
			Enabled bool   `json:"enabled"`
			Port    int    `json:"port"`
			Secret  string `json:"secret"`
			Tag     string `json:"tag"`
		} `json:"officialSponsor"`
	}
	if err := json.Unmarshal([]byte(settings), &parsed); err != nil {
		return OfficialSponsorConfig{}
	}
	cfg := OfficialSponsorConfig{
		Enabled: parsed.OfficialSponsor.Enabled,
		Port:    parsed.OfficialSponsor.Port,
		Secret:  strings.TrimSpace(parsed.OfficialSponsor.Secret),
		Tag:     strings.TrimSpace(parsed.OfficialSponsor.Tag),
	}
	return cfg
}
