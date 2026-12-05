//go:build windows

package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/casapps/casman/src/service"
	"golang.org/x/sys/windows"
	windowsvc "golang.org/x/sys/windows/svc"
)

type windowsUpdatePending struct {
	PreviousVersion  string `json:"previous_version"`
	AttemptedVersion string `json:"attempted_version"`
	InstallPath      string `json:"install_path"`
	Attempt          string `json:"attempt"`
	AttemptConsumed  bool   `json:"attempt_consumed"`
	WriterSID        string `json:"writer_sid"`
}

// WindowsUpdateIsPending reports whether startup still needs to finalize or roll back an update.
func WindowsUpdateIsPending(executable string) (bool, error) {
	absolute, err := filepath.Abs(executable)
	if err != nil {
		return false, err
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(absolute + ".update-pending.json")
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > 16<<10 {
		return false, errors.New("Windows update handoff record is invalid")
	}
	return true, nil
}

// BeginWindowsUpdateAttempt creates the protected one-shot SCM handoff record.
func BeginWindowsUpdateAttempt(executable, dataDir, previousVersion, attemptedVersion string) error {
	installPath, err := filepath.Abs(executable)
	if err != nil {
		return err
	}
	installPath, err = filepath.EvalSymlinks(installPath)
	if err != nil {
		return err
	}
	if strings.TrimSpace(previousVersion) == "" || strings.TrimSpace(attemptedVersion) == "" || filepath.Base(installPath) == "." {
		return errors.New("Windows update versions and install path are required")
	}
	writerSID, err := currentWindowsSID()
	if err != nil {
		return err
	}
	updateDir, err := prepareServerUpdateDirectory(dataDir)
	if err != nil {
		return err
	}
	readyPath := filepath.Join(updateDir, attemptedVersion+".ready")
	if err := os.Remove(readyPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stale Windows update readiness marker: %w", err)
	}
	record := windowsUpdatePending{
		PreviousVersion: previousVersion, AttemptedVersion: attemptedVersion,
		InstallPath: installPath, Attempt: attemptedVersion, WriterSID: writerSID.String(),
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return err
	}
	consumedRecord := record
	consumedRecord.AttemptConsumed = true
	consumedEncoded, err := json.Marshal(consumedRecord)
	if err != nil {
		return err
	}
	path := installPath + ".update-pending.json"
	consumedPath := path + ".consumed"
	if _, err := os.Lstat(path); err == nil {
		return errors.New("a Windows update is already pending")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := os.Lstat(consumedPath); err == nil {
		return errors.New("a Windows update handoff is already staged")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := writeWindowsPrivateAtomic(path, append(encoded, '\n')); err != nil {
		return fmt.Errorf("write Windows update handoff record: %w", err)
	}
	if err := protectWindowsUpdatePendingFile(path); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("protect Windows update handoff record: %w", err)
	}
	if err := writeWindowsPrivateAtomic(consumedPath, append(consumedEncoded, '\n')); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("prepare one-shot Windows update handoff: %w", err)
	}
	if err := protectWindowsUpdatePendingFile(consumedPath); err != nil {
		_ = os.Remove(path)
		_ = os.Remove(consumedPath)
		return fmt.Errorf("protect one-shot Windows update handoff: %w", err)
	}
	return nil
}

// PrepareWindowsUpdateStartup consumes one candidate start, finalizes a ready
// update, or restores the previous binary after a failed candidate start.
func PrepareWindowsUpdateStartup(executable, dataDir, configDir, runningVersion string, elevated bool) (bool, error) {
	path, err := filepath.Abs(executable)
	if err != nil {
		return false, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return false, err
	}
	pendingPath := path + ".update-pending.json"
	info, err := os.Lstat(pendingPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > 16<<10 {
		return false, errors.New("Windows update handoff record is not a regular bounded file")
	}
	data, err := readWindowsRegularFile(pendingPath, 16<<10)
	if err != nil {
		return false, err
	}
	var record windowsUpdatePending
	if err := json.Unmarshal(data, &record); err != nil {
		return false, errors.New("Windows update handoff record is invalid")
	}
	if record.AttemptedVersion == "" || record.Attempt != record.AttemptedVersion || record.PreviousVersion == "" || filepath.Clean(record.InstallPath) != filepath.Clean(path) {
		return false, errors.New("Windows update handoff record does not match the installed binary")
	}
	if err := verifyWindowsUpdatePendingOwner(pendingPath, record); err != nil {
		return false, err
	}
	if record.AttemptedVersion == runningVersion && !record.AttemptConsumed {
		consumedPath := pendingPath + ".consumed"
		consumedInfo, err := os.Lstat(consumedPath)
		if err != nil || !consumedInfo.Mode().IsRegular() || consumedInfo.Mode()&os.ModeSymlink != 0 || consumedInfo.Size() > 16<<10 {
			return false, errors.New("one-shot Windows update handoff is missing or invalid")
		}
		consumedData, err := readWindowsRegularFile(consumedPath, 16<<10)
		if err != nil {
			return false, err
		}
		var consumed windowsUpdatePending
		if err := json.Unmarshal(consumedData, &consumed); err != nil || !consumed.AttemptConsumed || consumed.Attempt != record.Attempt || consumed.AttemptedVersion != record.AttemptedVersion || consumed.WriterSID != record.WriterSID || filepath.Clean(consumed.InstallPath) != filepath.Clean(path) {
			return false, errors.New("one-shot Windows update handoff does not match the pending record")
		}
		if err := verifyWindowsUpdatePendingOwner(consumedPath, consumed); err != nil {
			return false, err
		}
		if err := replaceWindowsRollbackFile(consumedPath, pendingPath); err != nil {
			return false, fmt.Errorf("consume Windows update handoff record: %w", err)
		}
		return true, nil
	}
	updateDir, err := prepareServerUpdateDirectory(dataDir)
	if err != nil {
		return false, err
	}
	readyPath := filepath.Join(updateDir, record.AttemptedVersion+".ready")
	if record.AttemptedVersion == runningVersion && record.AttemptConsumed && windowsUpdateReady(readyPath, record.AttemptedVersion) {
		if !elevated {
			return false, nil
		}
		if err := finalizeWindowsUpdateAttempt(pendingPath, readyPath, configDir, elevated); err != nil {
			return false, fmt.Errorf("finalize Windows update: %w", err)
		}
		return false, nil
	}
	if !elevated {
		return false, errors.New("an unhealthy Windows update requires an elevated startup for rollback")
	}
	serviceWasRunning, err := stopWindowsServiceForUpdate()
	if err != nil {
		return false, err
	}
	if err := recoverPendingWindowsUpdate(path, configDir, pendingPath, pendingPath+".consumed", readyPath); err != nil {
		return false, fmt.Errorf("restore previous Windows server binary: %w", err)
	}
	if serviceWasRunning {
		if err := startWindowsServiceAfterUpdate(); err != nil {
			return false, err
		}
		return false, ErrWindowsUpdateRecovered
	}
	if err := RestartServer(); err != nil {
		return false, fmt.Errorf("restart restored Windows server binary: %w", err)
	}
	return false, ErrWindowsUpdateRecovered
}

func recoverPendingWindowsUpdate(executable, configDir, pendingPath, consumedPath, readyPath string) error {
	sid, err := currentWindowsSID()
	if err != nil {
		return err
	}
	owner, err := windowsOwner(executable)
	if err != nil || owner == nil {
		return errors.New("cannot verify installed binary owner during rollback")
	}
	_, metadataErr := os.Lstat(executable + ".previous.json")
	systemMode := metadataErr == nil || windows.GetCurrentProcessToken().IsElevated() && !owner.Equals(sid)
	slot, err := openWindowsRollbackSlot(executable, configDir, systemMode, false, sid)
	if err != nil {
		return err
	}
	metadata, _, err := readWindowsRollbackMetadata(slot)
	if err != nil {
		return err
	}
	snapshot, err := windowsRollbackSnapshotPath(slot, metadata)
	if err != nil {
		return err
	}
	if err := VerifyChecksum(snapshot, metadata.SHA256); err != nil {
		return fmt.Errorf("verify previous Windows server binary: %w", err)
	}
	if err := restoreWindowsSnapshot(executable, snapshot, metadata.SHA256); err != nil {
		return err
	}
	paths := []string{pendingPath, consumedPath, readyPath, snapshot, slot.metadataPath, slot.journalPath}
	if slot.system {
		paths = append(paths, windowsRollbackBackupPath(slot))
	}
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove completed Windows update recovery state: %w", err)
		}
	}
	return nil
}

// MarkWindowsUpdateReady records that the candidate bound and started serving.
func MarkWindowsUpdateReady(dataDir, version string) error {
	if strings.TrimSpace(version) == "" || filepath.Base(version) != version {
		return errors.New("Windows update version is invalid")
	}
	updateDir, err := prepareServerUpdateDirectory(dataDir)
	if err != nil {
		return err
	}
	path := filepath.Join(updateDir, version+".ready")
	if err := writeWindowsPrivateAtomic(path, []byte(version+"\n")); err != nil {
		return fmt.Errorf("write Windows update readiness marker: %w", err)
	}
	return protectWindowsUpdateReadyFile(path)
}

func stopWindowsServiceForUpdate() (bool, error) {
	manager := service.New("casman")
	status, err := manager.Status()
	if err != nil {
		if strings.Contains(status, "1060") || strings.Contains(strings.ToLower(status), "does not exist") {
			return false, nil
		}
		return false, fmt.Errorf("inspect Windows service state: %w", err)
	}
	state := windowsServiceState(status)
	if state == "STOPPED" {
		return false, nil
	}
	if state == "" {
		return false, errors.New("Windows service state is unrecognized")
	}
	if err := manager.Stop(); err != nil {
		return false, fmt.Errorf("stop Windows service for update: %w", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		status, err = manager.Status()
		if err != nil {
			return false, fmt.Errorf("wait for Windows service stop: %w", err)
		}
		if windowsServiceState(status) == "STOPPED" {
			return true, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false, errors.New("Windows service did not stop before update")
}

func windowsServiceState(status string) string {
	for _, line := range strings.Split(status, "\n") {
		fields := strings.Fields(strings.ToUpper(strings.TrimSpace(line)))
		if len(fields) >= 4 && fields[0] == "STATE" && fields[1] == ":" {
			return fields[len(fields)-1]
		}
	}
	return ""
}

func startWindowsServiceAfterUpdate() error {
	if err := service.New("casman").Start(); err != nil {
		return fmt.Errorf("start Windows service after update: %w", err)
	}
	return nil
}

func protectWindowsUpdatePendingFile(path string) error {
	if err := protectWindowsUpdateReadyFile(path); err != nil {
		return err
	}
	serviceSID, err := configuredWindowsServiceSID()
	if err != nil {
		return err
	}
	if serviceSID == nil {
		return nil
	}
	admins, err := windows.StringToSid("S-1-5-32-544")
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION, admins, nil, nil, nil)
}

func protectWindowsUpdateReadyFile(path string) error {
	sid, err := currentWindowsSID()
	if err != nil {
		return err
	}
	sddl := fmt.Sprintf("D:P(A;;FA;;;%s)(A;;FA;;;SY)(A;;FA;;;BA)", sid.String())
	serviceSID, err := configuredWindowsServiceSID()
	if err != nil {
		return fmt.Errorf("resolve Windows virtual service account: %w", err)
	}
	if serviceSID != nil {
		sddl = fmt.Sprintf("D:P(A;;FA;;;%s)(A;;FA;;;%s)(A;;FA;;;SY)(A;;FA;;;BA)", sid.String(), serviceSID.String())
	}
	descriptor, err := windows.SecurityDescriptorFromString(sddl)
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

func configuredWindowsServiceSID() (*windows.SID, error) {
	serviceSID, lookupErr := windowsServiceSID()
	if lookupErr == nil {
		return serviceSID, nil
	}
	isService, serviceErr := windowsvc.IsWindowsService()
	if serviceErr == nil && isService {
		return nil, lookupErr
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		output, err := exec.Command("sc", "query", "casman").CombinedOutput()
		if err == nil || !strings.Contains(string(output), "1060") {
			return nil, lookupErr
		}
	}
	return nil, nil
}

func windowsUpdateReady(path, version string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > 128 {
		return false
	}
	data, err := readWindowsRegularFile(path, 128)
	return err == nil && strings.TrimSpace(string(data)) == version
}

func waitForWindowsUpdateReady(path, version string, timeout time.Duration) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		if windowsUpdateReady(path, version) {
			return nil
		}
		select {
		case <-deadline.C:
			return errors.New("candidate readiness deadline expired")
		case <-ticker.C:
		}
	}
}

func finalizeWindowsUpdateAttempt(pendingPath, readyPath, configDir string, elevated bool) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	sid, err := currentWindowsSID()
	if err != nil {
		return err
	}
	owner, err := windowsOwner(executable)
	if err != nil || owner == nil {
		return errors.New("cannot verify installed binary owner while finalizing update")
	}
	systemMode := windows.GetCurrentProcessToken().IsElevated() && !owner.Equals(sid)
	if systemMode && !elevated {
		return errors.New("finalizing a system Windows update requires elevated startup")
	}
	slot, err := openWindowsRollbackSlot(executable, configDir, systemMode, false, sid)
	if err != nil {
		return err
	}
	metadata, _, err := readWindowsRollbackMetadata(slot)
	if err != nil {
		return err
	}
	snapshotPath, err := windowsRollbackSnapshotPath(slot, metadata)
	if err != nil {
		return err
	}
	paths := []string{snapshotPath, slot.metadataPath, slot.journalPath, pendingPath, pendingPath + ".consumed", readyPath}
	if slot.system {
		paths = append(paths, windowsRollbackBackupPath(slot))
	}
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func verifyWindowsUpdatePendingOwner(path string, record windowsUpdatePending) error {
	owner, err := windowsOwner(path)
	if err != nil || owner == nil {
		return errors.New("Windows update handoff owner cannot be verified")
	}
	if record.WriterSID == "" {
		return errors.New("Windows update handoff writer identity is missing")
	}
	writer, err := windows.StringToSid(record.WriterSID)
	if err != nil {
		return errors.New("Windows update handoff writer identity is invalid")
	}
	system, _ := windows.StringToSid("S-1-5-18")
	admins, _ := windows.StringToSid("S-1-5-32-544")
	if owner.Equals(writer) || system != nil && owner.Equals(system) || admins != nil && owner.Equals(admins) {
		return nil
	}
	return errors.New("Windows update handoff owner is invalid")
}

func windowsServiceSID() (*windows.SID, error) {
	account, err := windows.UTF16PtrFromString(`NT SERVICE\casman`)
	if err != nil {
		return nil, err
	}
	var sidSize, domainSize uint32
	var use uint32
	_ = windows.LookupAccountName(nil, account, nil, &sidSize, nil, &domainSize, &use)
	if sidSize == 0 || domainSize == 0 {
		return nil, errors.New("Windows service account SID is unavailable")
	}
	sidBuffer := make([]byte, sidSize)
	domainBuffer := make([]uint16, domainSize)
	sid := (*windows.SID)(unsafe.Pointer(&sidBuffer[0]))
	if err := windows.LookupAccountName(nil, account, sid, &sidSize, &domainBuffer[0], &domainSize, &use); err != nil {
		return nil, err
	}
	return sid, nil
}
