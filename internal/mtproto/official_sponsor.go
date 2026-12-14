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
