package updater

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

var errInvalidRollbackJournal = errors.New("rollback activation journal is invalid")
var ErrWindowsUpdateRecovered = errors.New("windows update rollback completed and the service was restarted")

type rollbackActivationJournal struct {
	Version          int             `json:"version"`
	CandidateSHA256  string          `json:"candidate_sha256"`
	NewFilename      string          `json:"new_filename"`
	HadPrevious      bool            `json:"had_previous"`
	PreviousFilename string          `json:"previous_filename,omitempty"`
	PreviousMetadata json.RawMessage `json:"previous_metadata,omitempty"`
}

func decodeRollbackActivationJournal(data []byte) (rollbackActivationJournal, error) {
	var journal rollbackActivationJournal
	if err := json.Unmarshal(data, &journal); err != nil {
		return rollbackActivationJournal{}, err
	}
	if journal.Version != 1 || len(journal.CandidateSHA256) != 64 || journal.NewFilename == "" || journal.HadPrevious != (len(journal.PreviousMetadata) > 0) {
		return rollbackActivationJournal{}, errInvalidRollbackJournal
	}
	if _, err := hex.DecodeString(journal.CandidateSHA256); err != nil {
		return rollbackActivationJournal{}, errInvalidRollbackJournal
	}
	if journal.HadPrevious && (journal.PreviousFilename == "" || !json.Valid(journal.PreviousMetadata)) {
		return rollbackActivationJournal{}, errInvalidRollbackJournal
	}
	return journal, nil
}

func safeFileVersion(value string) string {
	var result strings.Builder
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '.' || char == '-' {
			result.WriteRune(char)
		}
	}
	if result.Len() == 0 {
		return "unknown"
	}
	return result.String()
}
