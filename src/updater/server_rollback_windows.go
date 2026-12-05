//go:build windows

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

	"golang.org/x/sys/windows"
)

type windowsRollbackSlot struct {
	directory     string
	metadataPath  string
	journalPath   string
	installedPath string
	snapshotName  string
	system        bool
	ownerSID      *windows.SID
}

func readWindowsRollbackMetadata(slot windowsRollbackSlot) (windowsRollbackMetadata, []byte, error) {
	info, err := os.Lstat(slot.metadataPath)
	if err != nil {
		return windowsRollbackMetadata{}, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return windowsRollbackMetadata{}, nil, errors.New("rollback metadata is not a regular file")
	}
	owner, err := windowsOwner(slot.metadataPath)
	if err != nil || owner == nil || !owner.Equals(slot.ownerSID) {
		return windowsRollbackMetadata{}, nil, errors.New("rollback metadata owner is invalid")
	}
	data, err := readWindowsRegularFile(slot.metadataPath, 16<<10)
	if err != nil {
		return windowsRollbackMetadata{}, nil, err
	}
	var metadata windowsRollbackMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return windowsRollbackMetadata{}, nil, err
	}
	if filepath.Base(metadata.Filename) != metadata.Filename || metadata.Filename == "" || metadata.GOOS != runtime.GOOS || metadata.GOARCH != runtime.GOARCH || len(metadata.SHA256) != 64 || metadata.OwnerSID != slot.ownerSID.String() {
		return windowsRollbackMetadata{}, nil, errors.New("rollback metadata is invalid or incompatible")
	}
	if slot.system && metadata.Filename != slot.snapshotName {
		return windowsRollbackMetadata{}, nil, errors.New("system rollback metadata references an unexpected snapshot")
	}
	return metadata, data, nil
}

func windowsRollbackSnapshotPath(slot windowsRollbackSlot, metadata windowsRollbackMetadata) (string, error) {
	if filepath.Base(metadata.Filename) != metadata.Filename || metadata.Filename == "" || slot.system && metadata.Filename != slot.snapshotName {
		return "", errors.New("rollback metadata contains an invalid snapshot filename")
	}
	return filepath.Join(slot.directory, metadata.Filename), nil
}

func writeWindowsRollbackMetadata(slot windowsRollbackSlot, metadata windowsRollbackMetadata) error {
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	return writeWindowsPrivateAtomic(slot.metadataPath, append(encoded, '\n'))
}

func writeWindowsPrivateAtomic(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".casman-rollback-meta-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	cleanup := func() { _ = os.Remove(tempPath) }
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		cleanup()
		return err
	}
	if err := protectWindowsRollbackFile(tempPath); err != nil {
		_ = temp.Close()
		cleanup()
		return err
	}
	_, writeErr := temp.Write(data)
	syncErr := temp.Sync()
	closeErr := temp.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		cleanup()
		return err
	}
	if err := replaceWindowsRollbackFile(tempPath, path); err != nil {
		cleanup()
		return err
	}
	return protectWindowsRollbackFile(path)
}

func openWindowsRollbackSlot(executable, configDir string, systemMode, create bool, ownerSID *windows.SID) (windowsRollbackSlot, error) {
	if ownerSID == nil {
		return windowsRollbackSlot{}, errors.New("rollback requires a verified Windows identity")
	}
	if systemMode {
		directory := filepath.Dir(executable)
		owner, err := windowsOwner(directory)
		if err != nil || owner == nil {
			return windowsRollbackSlot{}, errors.New("system rollback cannot verify install directory ownership")
		}
		if !windows.GetCurrentProcessToken().IsElevated() {
			return windowsRollbackSlot{}, errors.New("system rollback requires an elevated administrator prompt")
		}
		slot := windowsRollbackSlot{
			directory: directory, metadataPath: executable + ".previous.json",
			journalPath: executable + ".previous.transaction.json", installedPath: executable,
			snapshotName: filepath.Base(executable) + ".previous", system: true, ownerSID: ownerSID,
		}
		if err := recoverWindowsRollbackSlot(slot); err != nil {
			return windowsRollbackSlot{}, fmt.Errorf("recover rollback activation: %w", err)
		}
		return slot, nil
	}
	if strings.TrimSpace(configDir) == "" {
		return windowsRollbackSlot{}, errors.New("user rollback requires the configured private directory")
	}
	configInfo, err := os.Lstat(configDir)
	if err != nil {
		return windowsRollbackSlot{}, err
	}
	if !configInfo.IsDir() || configInfo.Mode()&os.ModeSymlink != 0 {
		return windowsRollbackSlot{}, errors.New("user rollback requires a real config directory")
	}
	configOwner, err := windowsOwner(configDir)
	if err != nil || configOwner == nil || !configOwner.Equals(ownerSID) {
		return windowsRollbackSlot{}, errors.New("user rollback config directory is not owned by the effective Windows user")
	}
	updateDirectory := filepath.Join(configDir, "update")
	directory := filepath.Join(configDir, "update", "rollback")
	if create {
		if err := os.Mkdir(updateDirectory, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return windowsRollbackSlot{}, fmt.Errorf("create user update directory: %w", err)
		}
		if err := os.Mkdir(directory, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return windowsRollbackSlot{}, fmt.Errorf("create user rollback directory: %w", err)
		}
		if err := protectWindowsRollbackDirectory(updateDirectory); err != nil {
			return windowsRollbackSlot{}, fmt.Errorf("protect user update directory: %w", err)
		}
	}
	updateInfo, err := os.Lstat(updateDirectory)
	if err != nil {
		return windowsRollbackSlot{}, err
	}
	if !updateInfo.IsDir() || updateInfo.Mode()&os.ModeSymlink != 0 {
		return windowsRollbackSlot{}, errors.New("user rollback update directory is missing or invalid")
	}
	updateOwner, err := windowsOwner(updateDirectory)
	if err != nil || updateOwner == nil || !updateOwner.Equals(ownerSID) {
		return windowsRollbackSlot{}, errors.New("user rollback update directory is not owned by the effective Windows user")
	}
	if err := protectWindowsRollbackDirectory(updateDirectory); err != nil {
		return windowsRollbackSlot{}, fmt.Errorf("protect user update directory: %w", err)
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return windowsRollbackSlot{}, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return windowsRollbackSlot{}, errors.New("user rollback directory is missing or invalid")
	}
	owner, err := windowsOwner(directory)
	if err != nil || owner == nil || !owner.Equals(ownerSID) {
		return windowsRollbackSlot{}, errors.New("user rollback directory is not owned by the effective Windows user")
	}
	if err := protectWindowsRollbackDirectory(directory); err != nil {
		return windowsRollbackSlot{}, fmt.Errorf("protect user rollback directory: %w", err)
	}
	slot := windowsRollbackSlot{
		directory: directory, metadataPath: filepath.Join(directory, "rollback.json"), ownerSID: ownerSID,
		journalPath: filepath.Join(directory, "rollback.transaction.json"), installedPath: executable,
	}
	if err := recoverWindowsRollbackSlot(slot); err != nil {
		return windowsRollbackSlot{}, fmt.Errorf("recover rollback activation: %w", err)
	}
	return slot, nil
}

func protectWindowsRollbackFile(path string) error {
	sid, err := currentWindowsSID()
	if err != nil {
		return err
	}
	aclText := fmt.Sprintf("D:P(A;;FA;;;%s)(A;;FA;;;SY)(A;;FA;;;BA)", sid.String())
	descriptor, err := windows.SecurityDescriptorFromString(aclText)
	if err != nil {
		return err
	}
	acl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil)
}

func replaceWindowsRollbackFile(source, destination string) error {
	from, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func restoreWindowsRollbackSlot(slot windowsRollbackSlot, snapshotPath, backupPath string, previousMetadata []byte, previousErr error) error {
	var snapshotErr error
	if slot.system {
		if backupPath != "" {
			snapshotErr = copyWindowsRollbackFileAtomic(backupPath, snapshotPath)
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
		metadataErr = writeWindowsPrivateAtomic(slot.metadataPath, previousMetadata)
	}
	if err := errors.Join(snapshotErr, metadataErr); err != nil {
		return err
	}
	if err := os.Remove(slot.journalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if backupPath != "" {
		if err := os.Remove(backupPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func windowsRollbackBackupPath(slot windowsRollbackSlot) string {
	return filepath.Join(slot.directory, slot.snapshotName+".transaction-backup")
}

func recoverWindowsRollbackSlot(slot windowsRollbackSlot) error {
	info, err := os.Lstat(slot.journalPath)
	if errors.Is(err, os.ErrNotExist) {
		if !slot.system {
			return nil
		}
		backupPath := windowsRollbackBackupPath(slot)
		if _, backupErr := os.Lstat(backupPath); backupErr == nil {
			owner, ownerErr := windowsOwner(backupPath)
			if ownerErr != nil || owner == nil || !owner.Equals(slot.ownerSID) {
				return errors.New("orphaned rollback backup owner is invalid")
			}
			return os.Remove(backupPath)
		} else if !errors.Is(backupErr, os.ErrNotExist) {
			return backupErr
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("rollback activation journal is not a regular file")
	}
	owner, err := windowsOwner(slot.journalPath)
	if err != nil || owner == nil || !owner.Equals(slot.ownerSID) {
		return errors.New("rollback activation journal owner is invalid")
	}
	data, err := readWindowsRegularFile(slot.journalPath, 16<<10)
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
	installedHash, err := windowsChecksum(slot.installedPath)
	if err != nil {
		return err
	}
	backupPath := windowsRollbackBackupPath(slot)
	if installedHash == journal.CandidateSHA256 {
		metadata, _, err := readWindowsRollbackMetadata(slot)
		if err != nil || metadata.Filename != journal.NewFilename {
			return errors.New("installed update has no matching rollback metadata")
		}
		snapshotPath, err := windowsRollbackSnapshotPath(slot, metadata)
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
			var previousMetadata windowsRollbackMetadata
			if err := json.Unmarshal(journal.PreviousMetadata, &previousMetadata); err != nil || previousMetadata.Filename != journal.PreviousFilename || previousMetadata.GOOS != runtime.GOOS || previousMetadata.GOARCH != runtime.GOARCH || previousMetadata.OwnerSID != slot.ownerSID.String() {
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
			if err := copyWindowsRollbackFileAtomic(backupPath, snapshotPath); err != nil {
				return fmt.Errorf("restore prior system rollback snapshot: %w", err)
			}
		} else if err := os.Remove(snapshotPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if journal.HadPrevious {
			if err := writeWindowsPrivateAtomic(slot.metadataPath, append(journal.PreviousMetadata, '\n')); err != nil {
				return err
			}
		} else if err := os.Remove(slot.metadataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(slot.journalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(backupPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func copyWindowsRollbackFileAtomic(source, destination string) error {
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
	if err := protectWindowsRollbackFile(tempPath); err != nil {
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
	if err := replaceWindowsRollbackFile(tempPath, destination); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	return protectWindowsRollbackFile(destination)
}
