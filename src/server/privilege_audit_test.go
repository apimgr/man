package server

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestWarnIgnoredUserAuditGroup(t *testing.T) {
	var output bytes.Buffer
	previousWriter := log.Writer()
	previousFlags := log.Flags()
	log.SetOutput(&output)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(previousWriter)
		log.SetFlags(previousFlags)
	})

	warnIgnoredUserAuditGroup(true)
	if !strings.Contains(output.String(), "server.logs.audit.group is ignored in user mode") {
		t.Fatalf("user-mode warning = %q", output.String())
	}
	output.Reset()
	warnIgnoredUserAuditGroup(false)
	if output.Len() != 0 {
		t.Fatalf("system-mode warning output = %q, want empty", output.String())
	}
}
