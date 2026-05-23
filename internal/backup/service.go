package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/AI-Joe/coo/internal/config"
)

const (
	backupScript    = "backup.sh"
	restoreScript   = "restore.sh"
	retentionScript = "retention.sh"
)

type Service struct {
	cfg       config.Config
	scriptDir string
}

type Result struct {
	Script string
	Output string
}

func NewService(cfg config.Config, scriptDir string) *Service {
	return &Service{cfg: cfg, scriptDir: scriptDir}
}

func (s *Service) Backup(ctx context.Context, destinationDir string) (Result, error) {
	if err := requireAbsoluteDir("backup directory", destinationDir); err != nil {
		return Result{}, err
	}
	return s.run(ctx, backupScript, map[string]string{"BIMP_BACKUP_DIR": destinationDir})
}

func (s *Service) Restore(ctx context.Context, sourceDir string) (Result, error) {
	if err := requireAbsoluteDir("restore directory", sourceDir); err != nil {
		return Result{}, err
	}
	return s.run(ctx, restoreScript, map[string]string{"BIMP_RESTORE_DIR": sourceDir})
}

func (s *Service) ApplyRetention(ctx context.Context) (Result, error) {
	return s.run(ctx, retentionScript, nil)
}

func (s *Service) run(ctx context.Context, scriptName string, extraEnv map[string]string) (Result, error) {
	if err := s.validate(); err != nil {
		return Result{}, err
	}

	scriptPath := filepath.Join(s.scriptDir, scriptName)
	if info, err := os.Stat(scriptPath); err != nil {
		return Result{}, fmt.Errorf("stat script %q: %w", scriptPath, err)
	} else if info.IsDir() {
		return Result{}, fmt.Errorf("script %q is a directory", scriptPath)
	}

	cmd := exec.CommandContext(ctx, "bash", scriptPath)
	cmd.Env = append(os.Environ(), s.configEnv()...)
	for key, value := range extraEnv {
		cmd.Env = append(cmd.Env, key+"="+value)
	}

	output, err := cmd.CombinedOutput()
	result := Result{Script: scriptPath, Output: string(output)}
	if err != nil {
		return result, fmt.Errorf("run %s: %w: %s", scriptName, err, strings.TrimSpace(result.Output))
	}
	return result, nil
}

func (s *Service) validate() error {
	if s == nil {
		return errors.New("backup service is nil")
	}
	if strings.TrimSpace(s.scriptDir) == "" {
		return errors.New("script directory is required")
	}
	if err := s.cfg.Validate(); err != nil {
		return err
	}
	return nil
}

func (s *Service) configEnv() []string {
	return []string{
		config.EnvPostgresDSN + "=" + s.cfg.PostgresDSN,
		config.EnvMinIOEndpoint + "=" + s.cfg.MinIOEndpoint,
		config.EnvMinIOAccessKey + "=" + s.cfg.MinIOAccessKey,
		config.EnvMinIOSecretKey + "=" + s.cfg.MinIOSecretKey,
		config.EnvMinIOBucket + "=" + s.cfg.MinIOBucket,
	}
}

func requireAbsoluteDir(label string, path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("%s is required", label)
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%s must be an absolute host path", label)
	}
	return nil
}
