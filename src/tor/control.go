package tor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type ValidationIssue struct {
	Field      string `json:"field"`
	Message    string `json:"message"`
	MessageKey string `json:"-"`
}

func (s *Service) ProcessID() (int, bool) {
	if s == nil {
		return 0, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cmd == nil || s.cmd.Process == nil || s.stopped {
		return 0, false
	}
	return s.cmd.Process.Pid, true
}

func (s *Service) SetOnionAddressHistory(address string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.lastOnion = address
	s.loggedOnion = address
	s.mu.Unlock()
}

func (s *Service) Version(ctx context.Context) string {
	if s == nil {
		return "unknown"
	}
	binary := s.cfg.Binary
	if binary == "" {
		binary = DetectBinary()
	}
	if binary == "" {
		return "unknown"
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, binary, "--version").Output()
	if err != nil {
		return "unknown"
	}
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Tor version ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Tor version "))
		}
	}
	return "unknown"
}

func (s *Service) Validate(ctx context.Context) []ValidationIssue {
	issues := make([]ValidationIssue, 0)
	if s == nil {
		return append(issues, ValidationIssue{Field: "service", MessageKey: "errors.tor_service_unavailable"})
	}
	cfg := s.cfg
	if err := validateTorConfig(cfg); err != nil {
		issues = append(issues, ValidationIssue{Field: "config", MessageKey: "errors.tor_config_invalid"})
	}
	if cfg.DataDir == "" {
		issues = append(issues, ValidationIssue{Field: "data_dir", MessageKey: "errors.tor_data_directory_required"})
	}
	if cfg.ConfigDir == "" {
		issues = append(issues, ValidationIssue{Field: "config_dir", MessageKey: "errors.tor_config_directory_required"})
	}
	binary := cfg.Binary
	if binary == "" {
		binary = DetectBinary()
	}
	if binary == "" {
		issues = append(issues, ValidationIssue{Field: "binary", MessageKey: "errors.tor_executable_missing"})
		return issues
	}
	info, err := os.Stat(binary)
	if err != nil || info.IsDir() {
		issues = append(issues, ValidationIssue{Field: "binary", MessageKey: "errors.tor_executable_invalid"})
		return issues
	}
	if cfg.ConfigDir == "" {
		return issues
	}
	torrc := filepath.Join(cfg.ConfigDir, "torrc")
	if _, err := os.Stat(torrc); errors.Is(err, os.ErrNotExist) {
		return issues
	} else if err != nil {
		issues = append(issues, ValidationIssue{Field: "torrc", MessageKey: "errors.tor_config_unreadable"})
		return issues
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
	}
	command := exec.CommandContext(ctx, binary, "--defaults-torrc", os.DevNull, "--verify-config", "-f", torrc)
	if err := command.Run(); err != nil {
		issues = append(issues, ValidationIssue{Field: "torrc", MessageKey: "errors.tor_config_rejected"})
	}
	return issues
}
