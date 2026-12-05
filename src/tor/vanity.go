package tor

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha3"
	"crypto/sha512"
	"encoding/base32"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type VanityProgress struct {
	State          string   `json:"state"`
	Prefix         string   `json:"prefix,omitempty"`
	Workers        int      `json:"workers,omitempty"`
	Attempts       uint64   `json:"attempts,omitempty"`
	Rate           float64  `json:"rate,omitempty"`
	ElapsedSeconds float64  `json:"elapsed_seconds,omitempty"`
	Candidates     []string `json:"candidates,omitempty"`
}

type VanitySearch struct {
	mu       sync.Mutex
	cancel   context.CancelFunc
	started  time.Time
	prefix   string
	workers  int
	attempts atomic.Uint64
	found    string
}

func DeriveOnionAddress(publicKey []byte) (string, error) {
	if len(publicKey) != ed25519.PublicKeySize {
		return "", errors.New("tor v3 public key must be 32 bytes")
	}
	checksumInput := append([]byte(".onion checksum"), publicKey...)
	checksum := sha3.Sum256(append(checksumInput, 3))
	encoded := make([]byte, 0, 35)
	encoded = append(encoded, publicKey...)
	encoded = append(encoded, checksum[:2]...)
	encoded = append(encoded, 3)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(encoded)) + ".onion", nil
}

func FormatTorKeyFile(kind string, data []byte) ([]byte, error) {
	var header string
	switch kind {
	case "secret":
		if len(data) != ed25519.PrivateKeySize {
			return nil, errors.New("tor v3 secret key must be 64 bytes")
		}
		header = "== ed25519v1-secret: type0 ==\x00\x00\x00"
	case "public":
		if len(data) != ed25519.PublicKeySize {
			return nil, errors.New("tor v3 public key must be 32 bytes")
		}
		header = "== ed25519v1-public: type0 ==\x00\x00\x00"
	default:
		return nil, errors.New("unknown Tor key type")
	}
	return append([]byte(header), data...), nil
}

func ParseTorKeyFile(kind string, data []byte) ([]byte, error) {
	wantHeader := "== ed25519v1-secret: type0 =="
	wantSize := ed25519.PrivateKeySize
	switch kind {
	case "secret":
	case "public":
		wantHeader = "== ed25519v1-public: type0 =="
		wantSize = ed25519.PublicKeySize
	default:
		return nil, errors.New("unknown Tor key type")
	}
	headerBytes := []byte(wantHeader + "\x00\x00\x00")
	if len(data) != len(headerBytes)+wantSize || string(data[:len(headerBytes)]) != string(headerBytes) {
		return nil, errors.New("invalid Tor v3 key file header")
	}
	return append([]byte(nil), data[len(headerBytes):]...), nil
}

func ValidateKeyDirectory(directory string) (string, error) {
	if !filepath.IsAbs(directory) {
		return "", errors.New("tor key directory must be absolute")
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("tor key directory is missing or is not a regular directory")
	}
	secret, err := readPrivateRegularFile(filepath.Join(directory, "hs_ed25519_secret_key"), 256)
	if err != nil {
		return "", errors.New("tor secret key file is missing or malformed")
	}
	if _, err := ParseTorKeyFile("secret", secret); err != nil {
		return "", err
	}
	public, err := readPrivateRegularFile(filepath.Join(directory, "hs_ed25519_public_key"), 128)
	if err != nil {
		return "", errors.New("tor public key file is missing or malformed")
	}
	publicKey, err := ParseTorKeyFile("public", public)
	if err != nil {
		return "", err
	}
	hostname, err := readPrivateRegularFile(filepath.Join(directory, "hostname"), 128)
	if err != nil {
		return "", errors.New("tor hostname file is missing or malformed")
	}
	address, err := DeriveOnionAddress(publicKey)
	if err != nil || strings.TrimSpace(string(hostname)) != address {
		return "", errors.New("tor hostname does not match the public key")
	}
	return address, nil
}

func readPrivateRegularFile(path string, maxSize int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil, errors.New("not a regular file or exceeds size limit")
	}
	return os.ReadFile(path)
}

func ResolveVanityCandidate(dataDir, selector string) (string, string, error) {
	root := filepath.Join(dataDir, "vanity")
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	matches := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasSuffix(entry.Name(), ".onion") {
			continue
		}
		if selector != "" && !strings.HasPrefix(strings.TrimSuffix(entry.Name(), ".onion"), strings.TrimSuffix(selector, ".onion")) {
			continue
		}
		candidatePath := filepath.Join(root, entry.Name())
		address, err := ValidateKeyDirectory(candidatePath)
		if err == nil && address == entry.Name() {
			matches = append(matches, candidatePath)
		}
	}
	if len(matches) == 0 {
		return "", "", os.ErrNotExist
	}
	if len(matches) > 1 {
		addresses := make([]string, 0, len(matches))
		for _, match := range matches {
			addresses = append(addresses, filepath.Base(match))
		}
		return "", strings.Join(addresses, ","), errors.New("candidate selector is ambiguous")
	}
	address, err := ValidateKeyDirectory(matches[0])
	return matches[0], address, err
}

func InstallKeyDirectory(source, destination string) (installedPath string, err error) {
	address, err := ValidateKeyDirectory(source)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(destination) {
		return "", errors.New("tor site directory must be absolute")
	}
	if info, err := os.Lstat(destination); err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
		return "", errors.New("tor site path is not a regular directory")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := secureDir(destination); err != nil {
		return "", err
	}
	parent := filepath.Dir(destination)
	stage, err := os.MkdirTemp(parent, ".tor-key-stage-")
	if err != nil {
		return "", err
	}
	defer func() {
		if cleanupErr := os.RemoveAll(stage); cleanupErr != nil && err == nil {
			err = cleanupErr
		}
	}()
	backup := filepath.Join(stage, "backup")
	if err := os.Mkdir(backup, 0o700); err != nil {
		return "", err
	}
	files := []string{"hs_ed25519_secret_key", "hs_ed25519_public_key", "hostname"}
	for _, name := range files {
		content, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(stage, name), content, 0o600); err != nil {
			return "", err
		}
	}
	backedUp := make([]string, 0, len(files))
	installed := make([]string, 0, len(files))
	rollback := func() {
		for _, name := range installed {
			_ = os.Remove(filepath.Join(destination, name))
		}
		for _, name := range backedUp {
			_ = os.Rename(filepath.Join(backup, name), filepath.Join(destination, name))
		}
	}
	for _, name := range files {
		target := filepath.Join(destination, name)
		if info, err := os.Lstat(target); err == nil {
			if !info.Mode().IsRegular() {
				rollback()
				return "", errors.New("existing Tor key path is not a regular file")
			}
			if err := os.Rename(target, filepath.Join(backup, name)); err != nil {
				rollback()
				return "", err
			}
			backedUp = append(backedUp, name)
		} else if !errors.Is(err, os.ErrNotExist) {
			rollback()
			return "", err
		}
	}
	for _, name := range files {
		if err := os.Rename(filepath.Join(stage, name), filepath.Join(destination, name)); err != nil {
			rollback()
			return "", err
		}
		installed = append(installed, name)
	}
	for _, name := range files {
		if err := os.Chmod(filepath.Join(destination, name), 0o600); err != nil {
			rollback()
			return "", err
		}
	}
	return address, nil
}

func (s *Service) StartVanity(prefix string, workers int) error {
	if s == nil {
		return errors.New("tor: nil service")
	}
	if len(prefix) < 1 || len(prefix) > 6 {
		return errors.New("vanity prefix must be 1 to 6 characters")
	}
	for _, value := range prefix {
		if (value < 'a' || value > 'z') && (value < '2' || value > '7') {
			return errors.New("vanity prefix must use lowercase base32 characters a-z and 2-7")
		}
	}
	if workers == 0 {
		workers = runtime.NumCPU() - 1
		if workers < 1 {
			workers = 1
		}
	}
	if workers < 1 || workers > runtime.NumCPU() {
		return fmt.Errorf("workers must be between 1 and %d", runtime.NumCPU())
	}
	s.mu.Lock()
	if s.vanity == nil {
		s.vanity = &VanitySearch{}
	}
	search := s.vanity
	search.mu.Lock()
	if search.cancel != nil {
		search.mu.Unlock()
		s.mu.Unlock()
		return fmt.Errorf("vanity search already running for prefix %s", search.prefix)
	}
	ctx, cancel := context.WithCancel(context.Background())
	search.cancel, search.started, search.prefix, search.workers = cancel, time.Now(), prefix, workers
	search.found = ""
	search.attempts.Store(0)
	search.mu.Unlock()
	s.mu.Unlock()
	for worker := 0; worker < workers; worker++ {
		go search.vanityWorker(ctx, s.cfg.DataDir, prefix)
	}
	return nil
}

func (search *VanitySearch) vanityWorker(ctx context.Context, dataDir, prefix string) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			continue
		}
		search.attempts.Add(1)
		address, err := DeriveOnionAddress(public)
		if err != nil || !strings.HasPrefix(address, prefix) {
			continue
		}
		if !search.claimCandidate(address) {
			return
		}
		if err := writeVanityCandidate(dataDir, address, public, expandedEd25519Secret(private)); err != nil {
			search.mu.Lock()
			search.found = ""
			search.mu.Unlock()
			return
		}
		return
	}
}

func (search *VanitySearch) claimCandidate(address string) bool {
	search.mu.Lock()
	defer search.mu.Unlock()
	if search.cancel == nil || search.found != "" {
		return false
	}
	search.found = address
	search.cancel()
	search.cancel = nil
	return true
}

func expandedEd25519Secret(private ed25519.PrivateKey) []byte {
	hash := sha512.Sum512(private.Seed())
	hash[0] &= 248
	hash[31] &= 63
	hash[31] |= 64
	return append([]byte(nil), hash[:]...)
}

func writeVanityCandidate(dataDir, address string, public ed25519.PublicKey, private []byte) (err error) {
	if dataDir == "" {
		return errors.New("tor data directory is required")
	}
	root := filepath.Join(dataDir, "vanity")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(root, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, ".candidate-")
	if err != nil {
		return err
	}
	defer func() {
		if cleanupErr := os.RemoveAll(tmp); cleanupErr != nil && err == nil {
			err = cleanupErr
		}
	}()
	if err := os.Chmod(tmp, 0o700); err != nil {
		return err
	}
	secretFile, err := FormatTorKeyFile("secret", private)
	if err != nil {
		return err
	}
	publicFile, err := FormatTorKeyFile("public", public)
	if err != nil {
		return err
	}
	for name, content := range map[string][]byte{
		"hs_ed25519_secret_key": secretFile,
		"hs_ed25519_public_key": publicFile,
		"hostname":              []byte(address + "\n"),
	} {
		if err := os.WriteFile(filepath.Join(tmp, name), content, 0o600); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, filepath.Join(root, address)); err != nil {
		return err
	}
	return nil
}

func (s *Service) StopVanity() []string {
	if s == nil {
		return []string{}
	}
	s.mu.RLock()
	search := s.vanity
	s.mu.RUnlock()
	if search != nil {
		search.mu.Lock()
		if search.cancel != nil {
			search.cancel()
			search.cancel = nil
		}
		search.mu.Unlock()
	}
	return s.VanityCandidates()
}

func (s *Service) VanityStatus() VanityProgress {
	if s == nil {
		return VanityProgress{State: "idle", Candidates: []string{}}
	}
	s.mu.RLock()
	search := s.vanity
	s.mu.RUnlock()
	candidates := s.VanityCandidates()
	if search == nil {
		return VanityProgress{State: candidateState(candidates), Candidates: candidates}
	}
	search.mu.Lock()
	defer search.mu.Unlock()
	if search.started.IsZero() {
		return VanityProgress{State: candidateState(candidates), Candidates: candidates}
	}
	elapsed := time.Since(search.started).Seconds()
	var rate float64
	if elapsed > 0 {
		rate = float64(search.attempts.Load()) / elapsed
	}
	state := "running"
	if search.cancel == nil {
		state = candidateState(candidates)
	}
	return VanityProgress{State: state, Prefix: search.prefix, Workers: search.workers, Attempts: search.attempts.Load(), Rate: rate, ElapsedSeconds: elapsed, Candidates: candidates}
}

func candidateState(candidates []string) string {
	if len(candidates) > 0 {
		return "found"
	}
	return "idle"
}

func (s *Service) VanityCandidates() []string {
	if s == nil || s.cfg.DataDir == "" {
		return []string{}
	}
	entries, err := os.ReadDir(filepath.Join(s.cfg.DataDir, "vanity"))
	if err != nil {
		return []string{}
	}
	candidates := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && strings.HasSuffix(entry.Name(), ".onion") {
			if address, err := ValidateKeyDirectory(filepath.Join(s.cfg.DataDir, "vanity", entry.Name())); err == nil && address == entry.Name() {
				candidates = append(candidates, entry.Name())
			}
		}
	}
	return candidates
}
