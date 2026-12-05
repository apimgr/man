//go:build !windows

package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type serverRollbackSlot struct {
	directory     string
	metadataPath  string
	journalPath   string
	installedPath string
	snapshotName  string
	system        bool
	ownerUID      uint32
	ownerGID      uint32
}

func openServerRollbackSlot(executable, configDir string, systemMode, create bool) (serverRollbackSlot, error) {
	directory := filepath.Dir(executable)
	if systemMode {
		info, err := os.Lstat(directory)
		if err != nil {
			return serverRollbackSlot{}, err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return serverRollbackSlot{}, errors.New("system rollback requires a real install directory")
		}
		ownerUID, ownerGID, err := unixFileOwner(info)
		if err != nil || ownerUID != 0 || info.Mode().Perm()&0o022 != 0 {
			return serverRollbackSlot{}, errors.New("system rollback requires an administrator-owned install directory not writable by other users")
		}
		slot := serverRollbackSlot{
			directory: directory, metadataPath: executable + ".previous.json",
			journalPath: executable + ".previous.transaction.json", installedPath: executable,
			snapshotName: filepath.Base(executable) + ".previous", system: true,
			ownerUID: 0, ownerGID: ownerGID,
		}
		if err := recoverServerRollbackSlot(slot); err != nil {
			return serverRollbackSlot{}, fmt.Errorf("recover rollback activation: %w", err)
		}
		return slot, nil
	}
	if strings.TrimSpace(configDir) == "" {
		return serverRollbackSlot{}, errors.New("user rollback requires the configured private directory")
	}
	configInfo, err := os.Lstat(configDir)
	if err != nil {
		return serverRollbackSlot{}, err
	}
	if !configInfo.IsDir() || configInfo.Mode()&os.ModeSymlink != 0 {
		return serverRollbackSlot{}, errors.New("user rollback requires a real config directory")
	}
	configUID, _, err := unixFileOwner(configInfo)
	if err != nil || configUID != uint32(os.Geteuid()) {
		return serverRollbackSlot{}, errors.New("user rollback config directory is not owned by the effective user")
	}
	updateDirectory := filepath.Join(configDir, "update")
	if create {
		if err := os.Mkdir(updateDirectory, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return serverRollbackSlot{}, fmt.Errorf("create user update directory: %w", err)
		}
	}
	updateInfo, err := os.Lstat(updateDirectory)
	if err != nil {
		return serverRollbackSlot{}, err
	}
	if !updateInfo.IsDir() || updateInfo.Mode()&os.ModeSymlink != 0 {
		return serverRollbackSlot{}, errors.New("user update path is not a real directory")
	}
	updateUID, _, err := unixFileOwner(updateInfo)
	if err != nil || updateUID != uint32(os.Geteuid()) || updateInfo.Mode().Perm()&0o022 != 0 {
		return serverRollbackSlot{}, errors.New("user update path ownership or permissions are invalid")
	}
	directory = filepath.Join(updateDirectory, "rollback")
	if create {
		if err := os.Mkdir(directory, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return serverRollbackSlot{}, fmt.Errorf("create user rollback directory: %w", err)
		}
		if err := os.Chmod(directory, 0o700); err != nil {
			return serverRollbackSlot{}, fmt.Errorf("secure user rollback directory: %w", err)
		}
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return serverRollbackSlot{}, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o077 != 0 {
		return serverRollbackSlot{}, errors.New("user rollback directory is missing or not private")
	}
	ownerUID, ownerGID, err := unixFileOwner(info)
	if err != nil || ownerUID != uint32(os.Geteuid()) {
		return serverRollbackSlot{}, errors.New("user rollback directory is not owned by the effective user")
	}
	slot := serverRollbackSlot{
		directory: directory, metadataPath: filepath.Join(directory, "rollback.json"),
		journalPath: filepath.Join(directory, "rollback.transaction.json"), installedPath: executable,
		system: false, ownerUID: ownerUID, ownerGID: ownerGID,
	}
	if err := recoverServerRollbackSlot(slot); err != nil {
		return serverRollbackSlot{}, fmt.Errorf("recover rollback activation: %w", err)
	}
	return slot, nil
}

func snapshotServerBinary(slot serverRollbackSlot, executable, version string, info os.FileInfo, ownerUID, ownerGID uint32) (serverRollbackMetadata, string, error) {
	name := slot.snapshotName
	if !slot.system {
		name = fmt.Sprintf("casman-%s-%d.bin", safeFileVersion(version), time.Now().UTC().UnixNano())
	}
	temp, err := os.CreateTemp(slot.directory, ".casman-rollback-*.tmp")
	if err != nil {
		return serverRollbackMetadata{}, "", err
	}
	tempPath := temp.Name()
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempPath)
		return serverRollbackMetadata{}, "", err
	}
	input, err := os.Open(executable)
	if err != nil {
		_ = temp.Close()
		_ = os.Remove(tempPath)
		return serverRollbackMetadata{}, "", err
	}
	_, copyErr := io.Copy(temp, input)
	inputCloseErr := input.Close()
	syncErr := temp.Sync()
	closeErr := temp.Close()
	if err := errors.Join(copyErr, inputCloseErr, syncErr, closeErr); err != nil {
		_ = os.Remove(tempPath)
		return serverRollbackMetadata{}, "", err
	}
	hash, err := checksumFile(tempPath)
	if err != nil {
		_ = os.Remove(tempPath)
		return serverRollbackMetadata{}, "", err
	}
	metadata := serverRollbackMetadata{
		Filename: name, Version: version, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
		OwnerUID: ownerUID, OwnerGID: ownerGID, Mode: uint32(info.Mode().Perm()),
		SHA256: hash, CreatedAt: time.Now().UTC(),
	}
	return metadata, tempPath, nil
}

func activateServerRollbackSnapshot(slot serverRollbackSlot, metadata serverRollbackMetadata, tempPath string, previousMetadataBytes []byte, previousErr error, candidateSHA256 string) (string, string, error) {
	snapshotPath, err := serverRollbackSnapshotPath(slot, metadata)
	if err != nil {
		_ = os.Remove(tempPath)
		return "", "", err
	}
	backupPath := ""
	journal := rollbackActivationJournal{Version: 1, CandidateSHA256: candidateSHA256, NewFilename: metadata.Filename}
	if previousErr == nil {
		previousMetadata, _, err := readServerRollbackMetadata(slot)
		if err != nil {
			_ = os.Remove(tempPath)
			return "", "", err
		}
		journal.HadPrevious = true
		journal.PreviousFilename = previousMetadata.Filename
		journal.PreviousMetadata = append(json.RawMessage(nil), previousMetadataBytes...)
	}
	if slot.system {
		if journal.HadPrevious {
			previousMetadata, err := decodeServerRollbackMetadata(journal.PreviousMetadata)
			if err != nil {
				_ = os.Remove(tempPath)
				return "", "", err
			}
			previousPath, err := serverRollbackSnapshotPath(slot, previousMetadata)
			if err != nil {
				_ = os.Remove(tempPath)
				return "", "", err
			}
			backupPath = serverRollbackBackupPath(slot)
			if err := copyPrivateFile(previousPath, backupPath); err != nil {
				_ = os.Remove(tempPath)
				return "", "", fmt.Errorf("preserve previous system rollback snapshot: %w", err)
			}
			if err := syncDirectory(slot.directory); err != nil {
				_ = os.Remove(backupPath)
				_ = os.Remove(tempPath)
				return "", "", fmt.Errorf("sync previous system rollback snapshot backup: %w", err)
			}
		} else {
			if _, err := os.Lstat(snapshotPath); err == nil {
				_ = os.Remove(tempPath)
				return "", "", errors.New("system rollback snapshot exists without valid metadata")
			} else if !errors.Is(err, os.ErrNotExist) {
				_ = os.Remove(tempPath)
				return "", "", err
			}
		}
	}
	journalBytes, err := json.Marshal(journal)
	if err == nil {
		err = writePrivateAtomic(slot.journalPath, append(journalBytes, '\n'))
	}
	if err == nil {
		err = syncDirectory(slot.directory)
	}
	if err != nil {
		if backupPath != "" {
			_ = os.Remove(backupPath)
		}
		_ = os.Remove(tempPath)
		return "", "", fmt.Errorf("write rollback activation journal: %w", err)
	}
	if err := os.Rename(tempPath, snapshotPath); err != nil {
		_ = os.Remove(tempPath)
		_ = recoverServerRollbackSlot(slot)
		return "", "", fmt.Errorf("install rollback snapshot: %w", err)
	}
	if err := syncDirectory(slot.directory); err != nil {
		_ = restoreServerRollbackSlot(slot, snapshotPath, backupPath, previousMetadataBytes, previousErr)
		return "", "", fmt.Errorf("sync rollback snapshot directory: %w", err)
	}
	encoded, err := json.Marshal(metadata)
	if err == nil {
		err = writePrivateAtomic(slot.metadataPath, append(encoded, '\n'))
	}
	if err != nil {
		_ = restoreServerRollbackSlot(slot, snapshotPath, backupPath, previousMetadataBytes, previousErr)
		return "", "", fmt.Errorf("write rollback metadata: %w", err)
	}
	if err := syncDirectory(slot.directory); err != nil {
		_ = restoreServerRollbackSlot(slot, snapshotPath, backupPath, previousMetadataBytes, previousErr)
		return "", "", fmt.Errorf("sync rollback metadata directory: %w", err)
	}
	return snapshotPath, backupPath, nil
}

func restoreServerRollbackSlot(slot serverRollbackSlot, snapshotPath, backupPath string, previousMetadataBytes []byte, previousErr error) error {
	var snapshotErr error
	if slot.system {
		if backupPath != "" {
			snapshotErr = copyPrivateFileAtomic(backupPath, snapshotPath)
		} else if errors.Is(previousErr, os.ErrNotExist) {
			snapshotErr = os.Remove(snapshotPath)
			if errors.Is(snapshotErr, os.ErrNotExist) {
				snapshotErr = nil
			}
		}
	} else {
		snapshotErr = os.Remove(snapshotPath)
		if errors.Is(snapshotErr, os.ErrNotExist) {
			snapshotErr = nil
		}
	}
	var metadataErr error
	if errors.Is(previousErr, os.ErrNotExist) {
		metadataErr = os.Remove(slot.metadataPath)
		if errors.Is(metadataErr, os.ErrNotExist) {
			metadataErr = nil
		}
	} else if previousErr == nil {
		metadataErr = writePrivateAtomic(slot.metadataPath, previousMetadataBytes)
	}
	if err := errors.Join(snapshotErr, metadataErr); err != nil {
		return err
	}
	if err := syncDirectory(slot.directory); err != nil {
		return err
	}
	if err := os.Remove(slot.journalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := syncDirectory(slot.directory); err != nil {
		return err
	}
	if backupPath != "" {
		if err := os.Remove(backupPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return syncDirectory(slot.directory)
	}
	return nil
}

func serverRollbackBackupPath(slot serverRollbackSlot) string {
	return filepath.Join(slot.directory, slot.snapshotName+".transaction-backup")
}

func decodeServerRollbackMetadata(data []byte) (serverRollbackMetadata, error) {
	var metadata serverRollbackMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return serverRollbackMetadata{}, err
	}
	return metadata, nil
}

func recoverServerRollbackSlot(slot serverRollbackSlot) error {
	data, err := readRollbackJournal(slot)
	if errors.Is(err, os.ErrNotExist) {
		if !slot.system {
			return nil
		}
		backupPath := serverRollbackBackupPath(slot)
		if _, backupErr := os.Lstat(backupPath); backupErr == nil {
			if removeErr := os.Remove(backupPath); removeErr != nil {
				return removeErr
			}
			return syncDirectory(slot.directory)
		} else if !errors.Is(backupErr, os.ErrNotExist) {
			return backupErr
		}
		return nil
	}
	if err != nil {
		return err
	}
	journal, err := decodeRollbackActivationJournal(data)
	if err != nil {
		return err
	}
	if journal.NewFilename != slot.snapshotName && (filepath.Base(journal.NewFilename) != journal.NewFilename || !strings.HasPrefix(journal.NewFilename, "casman-")) {
		return errInvalidRollbackJournal
	}
	installedHash, err := checksumFile(slot.installedPath)
	if err != nil {
		return err
	}
	committed := installedHash == journal.CandidateSHA256
	backupPath := serverRollbackBackupPath(slot)
	if committed {
		metadata, _, err := readServerRollbackMetadata(slot)
		if err != nil || metadata.Filename != journal.NewFilename {
			return errors.New("installed update has no matching rollback metadata")
		}
		snapshotPath, err := serverRollbackSnapshotPath(slot, metadata)
		if err != nil || VerifyChecksum(snapshotPath, metadata.SHA256) != nil {
			return errors.New("installed update rollback snapshot failed integrity validation")
		}
		if journal.HadPrevious && !slot.system && journal.PreviousFilename != metadata.Filename {
			if filepath.Base(journal.PreviousFilename) != journal.PreviousFilename || !strings.HasPrefix(journal.PreviousFilename, "casman-") {
				return errInvalidRollbackJournal
			}
			if err := os.Remove(filepath.Join(slot.directory, journal.PreviousFilename)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	} else {
		if journal.HadPrevious {
			previousMetadata, err := decodeServerRollbackMetadata(journal.PreviousMetadata)
			if err != nil || previousMetadata.Filename != journal.PreviousFilename || previousMetadata.GOOS != runtime.GOOS || previousMetadata.GOARCH != runtime.GOARCH || previousMetadata.OwnerUID != slot.ownerUID {
				return errInvalidRollbackJournal
			}
			previousPath := filepath.Join(slot.directory, previousMetadata.Filename)
			if slot.system {
				previousPath = backupPath
			}
			if VerifyChecksum(previousPath, previousMetadata.SHA256) != nil {
				return errors.New("prior rollback snapshot failed integrity validation during recovery")
			}
		}
		snapshotPath := filepath.Join(slot.directory, journal.NewFilename)
		if slot.system && journal.HadPrevious {
			if err := copyPrivateFileAtomic(backupPath, snapshotPath); err != nil {
				return fmt.Errorf("restore prior system rollback snapshot: %w", err)
			}
		} else if err := os.Remove(snapshotPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if journal.HadPrevious {
			if err := writePrivateAtomic(slot.metadataPath, append(journal.PreviousMetadata, '\n')); err != nil {
				return err
			}
		} else if err := os.Remove(slot.metadataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(slot.journalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := syncDirectory(slot.directory); err != nil {
		return err
	}
	if err := os.Remove(backupPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return syncDirectory(slot.directory)
}

func readRollbackJournal(slot serverRollbackSlot) ([]byte, error) {
	info, err := os.Lstat(slot.journalPath)
	if err != nil {
		return nil, err
	}
	ownerUID, _, err := unixFileOwner(info)
	if err != nil || ownerUID != slot.ownerUID || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm() != 0o600 {
		return nil, errors.New("rollback activation journal ownership or permissions are invalid")
	}
	return readPrivateRegularFile(slot.journalPath, 16<<10)
}

func copyPrivateFileAtomic(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(destination), ".casman-rollback-restore-*.tmp")
	if err != nil {
		_ = input.Close()
		return err
	}
	tempPath := temp.Name()
	if err := temp.Chmod(0o600); err != nil {
		_ = input.Close()
		_ = temp.Close()
		_ = os.Remove(tempPath)
		return err
	}
	_, copyErr := io.Copy(temp, input)
	inputCloseErr := input.Close()
	syncErr := temp.Sync()
	closeErr := temp.Close()
	if err := errors.Join(copyErr, inputCloseErr, syncErr, closeErr); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	if err := os.Rename(tempPath, destination); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	return syncDirectory(filepath.Dir(destination))
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = directory.Close() }()
	return directory.Sync()
}

func readServerRollbackMetadata(slot serverRollbackSlot) (serverRollbackMetadata, []byte, error) {
	info, err := os.Lstat(slot.metadataPath)
	if err != nil {
		return serverRollbackMetadata{}, nil, err
	}
	ownerUID, _, err := unixFileOwner(info)
	if err != nil || ownerUID != slot.ownerUID || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm() != 0o600 {
		return serverRollbackMetadata{}, nil, errors.New("rollback metadata ownership or permissions are invalid")
	}
	data, err := readPrivateRegularFile(slot.metadataPath, 16<<10)
	if err != nil {
		return serverRollbackMetadata{}, nil, err
	}
	var metadata serverRollbackMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return serverRollbackMetadata{}, nil, err
	}
	if filepath.Base(metadata.Filename) != metadata.Filename || metadata.Filename == "" || len(metadata.SHA256) != 64 || metadata.GOOS != runtime.GOOS || metadata.GOARCH != runtime.GOARCH || metadata.OwnerUID != slot.ownerUID {
		return serverRollbackMetadata{}, nil, errors.New("rollback metadata is invalid or incompatible")
	}
	if slot.system && metadata.Filename != slot.snapshotName {
		return serverRollbackMetadata{}, nil, errors.New("system rollback metadata references an unexpected snapshot")
	}
	return metadata, data, nil
}

func serverRollbackSnapshotPath(slot serverRollbackSlot, metadata serverRollbackMetadata) (string, error) {
	if filepath.Base(metadata.Filename) != metadata.Filename || metadata.Filename == "" {
		return "", errors.New("rollback metadata contains an invalid snapshot name")
	}
	if slot.system && metadata.Filename != slot.snapshotName {
		return "", errors.New("system rollback metadata references an unexpected snapshot")
	}
	return filepath.Join(slot.directory, metadata.Filename), nil
}
