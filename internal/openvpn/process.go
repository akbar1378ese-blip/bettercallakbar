package openvpn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

func GetBinaryName() string {
	name := fmt.Sprintf("openvpn-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// GetPrivateBinaryName returns a dedicated binary name used by x-ui so its
// OpenVPN process is distinguishable from other panels (e.g. vpn-ui) that may
// enforce OpenVPN exclusivity by process name/path.
func GetPrivateBinaryName() string {
	if runtime.GOOS == "windows" {
		return "x-ui-openvpn.exe"
	}
	return "x-ui-openvpn"
}

func ensurePrivateBinary(systemPath string) string {
	privatePath := filepath.Join(config.GetBinFolderPath(), GetPrivateBinaryName())
	if info, err := os.Stat(privatePath); err == nil && !info.IsDir() {
		return privatePath
	}
	_ = os.MkdirAll(config.GetBinFolderPath(), 0o755)
	data, err := os.ReadFile(systemPath)
	if err != nil {
		return systemPath
	}
	if err := os.WriteFile(privatePath, data, 0o755); err != nil {
		return systemPath
	}
	return privatePath
}

func GetBinaryPath() string {
	bundled := filepath.Join(config.GetBinFolderPath(), GetBinaryName())
	if info, err := os.Stat(bundled); err == nil && !info.IsDir() {
		return bundled
	}
	private := filepath.Join(config.GetBinFolderPath(), GetPrivateBinaryName())
	if info, err := os.Stat(private); err == nil && !info.IsDir() {
		return private
	}
	if found, err := exec.LookPath("openvpn"); err == nil {
		return ensurePrivateBinary(found)
	}
	return bundled
}

var (
	gracefulStopTimeout = 6 * time.Second
	forceStopTimeout    = 2 * time.Second
)

type logWriter struct {
	mu       sync.Mutex
	label    string
	buf      string
	lastLine string
}

func (w *logWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf += string(p)
	for {
		index := strings.IndexByte(w.buf, '\n')
		if index < 0 {
			break
		}
		line := w.buf[:index]
		w.buf = w.buf[index+1:]
		w.emitLocked(line)
	}
	return len(p), nil
}

func (w *logWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.buf != "" {
		line := w.buf
		w.buf = ""
		w.emitLocked(line)
	}
}

func (w *logWriter) emitLocked(line string) {
	trimmed := strings.TrimSpace(strings.TrimRight(line, "\r"))
	if trimmed == "" {
		return
	}
	w.lastLine = trimmed
	logger.Infof("openvpn: %s | %s", w.label, trimmed)
}

func (w *logWriter) LastLine() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lastLine
}

type Process struct {
	cmd             *exec.Cmd
	done            chan struct{}
	configPath      string
	logWriter       *logWriter
	exitErr         error
	intentionalStop atomic.Bool
	onExit          func()
}

func newProcess(configPath, label string) *Process {
	return &Process{configPath: configPath, logWriter: &logWriter{label: label}}
}

func (p *Process) IsRunning() bool {
	if p.cmd == nil || p.cmd.Process == nil {
		return false
	}
	if p.done != nil {
		select {
		case <-p.done:
			return false
		default:
		}
	}
	return p.cmd.ProcessState == nil
}

func (p *Process) GetResult() string {
	if line := p.logWriter.LastLine(); line != "" {
		return line
	}
	if p.exitErr != nil {
		return p.exitErr.Error()
	}
	return ""
}

func (p *Process) Start() error {
	if p.IsRunning() {
		return errors.New("openvpn is already running")
	}
	cmd := exec.CommandContext(context.Background(), GetBinaryPath(), "--config", p.configPath)
	cmd.Stdout = p.logWriter
	cmd.Stderr = p.logWriter
	p.cmd = cmd
	p.done = make(chan struct{})
	p.exitErr = nil
	p.intentionalStop.Store(false)
	if err := cmd.Start(); err != nil {
		close(p.done)
		p.cmd = nil
		return err
	}
	go p.wait(cmd)
	return nil
}

func (p *Process) wait(cmd *exec.Cmd) {
	defer close(p.done)
	err := cmd.Wait()
	p.logWriter.Flush()
	if err == nil || p.intentionalStop.Load() {
		return
	}
	logger.Errorf("openvpn: process exited: %v", err)
	p.exitErr = err
	if p.onExit != nil {
		go p.onExit()
	}
}

func (p *Process) Stop() error {
	if !p.IsRunning() {
		return errors.New("openvpn is not running")
	}
	p.intentionalStop.Store(true)
	if runtime.GOOS == "windows" {
		if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		return p.waitForExit(forceStopTimeout)
	}
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		if errors.Is(err, os.ErrProcessDone) {
			return p.waitForExit(forceStopTimeout)
		}
		return err
	}
	if err := p.waitForExit(gracefulStopTimeout); err == nil {
		return nil
	}
	logger.Warning("openvpn: did not stop after SIGTERM, killing process")
	if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return p.waitForExit(forceStopTimeout)
}

func (p *Process) waitForExit(timeout time.Duration) error {
	if p.done == nil {
		return nil
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-p.done:
		return nil
	case <-timer.C:
		return fmt.Errorf("timed out waiting for openvpn to stop after %s", timeout)
	}
}

// EnsureCoexistence makes a best-effort adjustment so other local OpenVPN
// exclusivity watchdogs (e.g. vpn-ui's ovpn-exclusive.sh) do not kill x-ui
// managed OpenVPN processes.
func EnsureCoexistence() {
	const marker = "# x-ui-openvpn-coexist"
	script := "/usr/local/bin/ovpn-exclusive.sh"
	data, err := os.ReadFile(script)
	if err != nil {
		return
	}
	content := string(data)
	if strings.Contains(content, marker) {
		return
	}
	if !strings.Contains(strings.ToLower(content), "openvpn") {
		return
	}
	patched := content
	repls := []struct{ old, new string }{
		{"pgrep -af openvpn", "pgrep -af openvpn | grep -v 'x-ui-openvpn' | grep -v '/usr/local/x-ui/bin/openvpn/'"},
		{"pgrep -f openvpn", "pgrep -f openvpn | grep -v 'x-ui-openvpn' | grep -v '/usr/local/x-ui/bin/openvpn/'"},
		{"pkill -f openvpn", "pkill -f 'openvpn' # x-ui-openvpn-coexist: disabled broad pkill"},
		{"killall openvpn", "# killall openvpn " + marker},
	}
	for _, r := range repls {
		if strings.Contains(patched, r.old) && !strings.Contains(patched, "x-ui-openvpn-coexist") {
			patched = strings.ReplaceAll(patched, r.old, r.new)
		}
	}
	if patched == content {
		return
	}
	if !strings.HasPrefix(patched, "#!") {
		return
	}
	patched = strings.Replace(patched, "\n", "\n"+marker+"\n", 1)
	_ = os.WriteFile(script, []byte(patched), 0o755)
}
