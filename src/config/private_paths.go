package config

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func enforcePrivate(paths PathConfig) error {
	privatePaths := []string{
		filepath.Join(paths.ConfigDir, "server.yml"),
		filepath.Join(paths.ConfigDir, "secrets.yml"),
		filepath.Join(paths.ConfigDir, "assets"),
		filepath.Join(paths.ConfigDir, "ssl"),
		filepath.Join(paths.ConfigDir, "tor"),
		filepath.Join(paths.ConfigDir, "i2p"),
		filepath.Join(paths.ConfigDir, "security"),
		filepath.Join(paths.DataDir, "security"),
		filepath.Join(paths.DataDir, "assets"),
		filepath.Join(paths.DataDir, "tor"),
	}
	if runtime.GOOS == "windows" {
		if !isPrivilegedContext() {
			return nil
		}
		windowsPrivatePaths := append(privatePaths, ConfigAreaDir(paths.ConfigDir))
		for _, path := range windowsPrivatePaths {
			if _, err := os.Lstat(path); os.IsNotExist(err) {
				continue
			} else if err != nil {
				return fmt.Errorf("inspect private path %s: %w", path, err)
			}
			args := []string{path, "/inheritance:r", "/grant:r", `NT SERVICE\` + ProjectName + ":(OI)(CI)F", "NT AUTHORITY\\SYSTEM:(OI)(CI)F", "BUILTIN\\Administrators:(OI)(CI)F", "/T", "/C", "/Q"}
			if output, err := exec.Command("icacls", args...).CombinedOutput(); err != nil {
				return fmt.Errorf("secure private path %s with icacls: %w: %s", path, err, strings.TrimSpace(string(output)))
			}
		}
		return nil
	}
	for _, path := range privatePaths {
		if err := enforcePrivateTree(path); err != nil {
			return err
		}
	}
	if err := enforceConfigAreaDirectory(ConfigAreaDir(paths.ConfigDir)); err != nil {
		return err
	}
	return nil
}

func migrateBrandingAssets(configDir, dataDir string) error {
	oldDir := filepath.Join(configDir, "assets")
	newDir := filepath.Join(dataDir, "assets")
	if filepath.Clean(oldDir) == filepath.Clean(newDir) {
		return nil
	}
	info, err := os.Lstat(oldDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect legacy branding assets: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("legacy branding assets %s must be a directory", oldDir)
	}
	if newInfo, err := os.Lstat(newDir); err == nil {
		if newInfo.Mode()&os.ModeSymlink != 0 || !newInfo.IsDir() {
			return fmt.Errorf("branding assets path %s must be a directory", newDir)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect branding assets directory: %w", err)
	}
	if err := os.MkdirAll(newDir, 0o700); err != nil {
		return fmt.Errorf("create branding assets directory: %w", err)
	}
	if err := os.Chmod(newDir, 0o700); err != nil {
		return fmt.Errorf("secure branding assets directory: %w", err)
	}
	entries, err := os.ReadDir(oldDir)
	if err != nil {
		return fmt.Errorf("read legacy branding assets: %w", err)
	}
	conflict := false
	for _, entry := range entries {
		source := filepath.Join(oldDir, entry.Name())
		destination := filepath.Join(newDir, entry.Name())
		sourceInfo, err := os.Lstat(source)
		if err != nil {
			return fmt.Errorf("inspect legacy branding asset %s: %w", entry.Name(), err)
		}
		if !sourceInfo.Mode().IsRegular() {
			return fmt.Errorf("legacy branding asset %s is not a regular file", entry.Name())
		}
		if _, err := os.Lstat(destination); err == nil {
			conflict = true
			continue
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("inspect branding asset destination %s: %w", entry.Name(), err)
		}
		input, err := os.Open(source)
		if err != nil {
			return fmt.Errorf("open legacy branding asset %s: %w", entry.Name(), err)
		}
		output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			_ = input.Close()
			return fmt.Errorf("create branding asset %s: %w", entry.Name(), err)
		}
		hash := sha256.New()
		_, copyErr := io.Copy(io.MultiWriter(output, hash), input)
		inputErr := input.Close()
		outputErr := output.Sync()
		closeErr := output.Close()
		if copyErr != nil || inputErr != nil || outputErr != nil || closeErr != nil {
			_ = os.Remove(destination)
			return fmt.Errorf("copy legacy branding asset %s: %w", entry.Name(), errors.Join(copyErr, inputErr, outputErr, closeErr))
		}
		if err := os.Chmod(destination, 0o600); err != nil {
			_ = os.Remove(destination)
			return fmt.Errorf("secure branding asset %s: %w", entry.Name(), err)
		}
		copied, err := os.Open(destination)
		if err != nil {
			return fmt.Errorf("verify branding asset %s: %w", entry.Name(), err)
		}
		check := sha256.New()
		_, verifyErr := io.Copy(check, copied)
		verifyCloseErr := copied.Close()
		if verifyErr != nil || verifyCloseErr != nil || string(hash.Sum(nil)) != string(check.Sum(nil)) {
			_ = os.Remove(destination)
			return fmt.Errorf("verify copied branding asset %s: %w", entry.Name(), errors.Join(verifyErr, verifyCloseErr, fmt.Errorf("content digest mismatch")))
		}
		if err := os.Remove(source); err != nil {
			return fmt.Errorf("remove migrated branding asset %s: %w", entry.Name(), err)
		}
	}
	if conflict {
		log.Printf("WARNING: legacy branding assets remain in %s because a file with the same name already exists in %s", oldDir, newDir)
		return nil
	}
	if err := os.Remove(oldDir); err != nil {
		return fmt.Errorf("remove legacy branding assets directory: %w", err)
	}
	return nil
}

func enforceConfigAreaDirectory(path string) error {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect private path %s: %w", path, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("config area path %s must be a directory", path)
	}
	if info.Mode().Perm() != 0o700 {
		if err := os.Chmod(path, 0o700); err != nil {
			if info.Mode().Perm()&0o022 != 0 {
				return fmt.Errorf("config area directory %s is group or world writable and cannot be secured: %w", path, err)
			}
			log.Printf("WARNING: using read-only config area directory %s: %v", path, err)
		}
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Errorf("read private directory %s: %w", path, err)
	}
	for _, entry := range entries {
		entryPath := filepath.Join(path, entry.Name())
		resolved, err := filepath.EvalSymlinks(entryPath)
		if err != nil {
			log.Printf("WARNING: ignoring config area entry %s: %v", entryPath, err)
			continue
		}
		target, err := os.Stat(resolved)
		if err != nil {
			log.Printf("WARNING: ignoring config area entry %s: %v", entryPath, err)
			continue
		}
		if !target.Mode().IsRegular() {
			continue
		}
		linkInfo, err := os.Lstat(entryPath)
		if err != nil {
			log.Printf("WARNING: ignoring config area entry %s: %v", entryPath, err)
			continue
		}
		if linkInfo.Mode()&os.ModeSymlink != 0 {
			if target.Mode().Perm()&0o022 != 0 {
				log.Printf("WARNING: ignoring symlinked config area file %s with unsafe permissions", entryPath)
			}
			continue
		}
		if target.Mode().Perm() != 0o600 {
			if err := os.Chmod(resolved, 0o600); err != nil {
				if target.Mode().Perm()&0o022 != 0 {
					log.Printf("WARNING: ignoring config area file %s with unsafe permissions: %v", entryPath, err)
					continue
				}
				log.Printf("WARNING: using read-only config area file %s: %v", entryPath, err)
			}
		}
	}
	return nil
}

// EnforcePrivatePaths applies the private-path mode and symlink checks before
// the server drops privileges.
func EnforcePrivatePaths(paths PathConfig) error { return enforcePrivate(paths) }

func enforcePrivateTree(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect private path %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("private path %s is a symbolic link; refusing to follow it", path)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return fmt.Errorf("private path %s has unsupported mode %s", path, info.Mode().Type())
	}
	want := os.FileMode(0o600)
	if info.IsDir() {
		want = 0o700
	}
	if info.Mode().Perm() != want {
		if err := os.Chmod(path, want); err != nil {
			return fmt.Errorf("set private path %s mode to %04o: %w", path, want, err)
		}
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Errorf("read private directory %s: %w", path, err)
	}
	for _, entry := range entries {
		if err := enforcePrivateTree(filepath.Join(path, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}
