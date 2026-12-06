package submitid

import (
	"strings"
	"testing"
	"time"
)

func TestIssueAndVerify(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	value, err := Issue(key, now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	issued, valid := Verify(key, value, now.Add(time.Hour))
	if !valid || !issued.Equal(now) {
		t.Fatalf("Verify = (%v, %t), want (%v, true)", issued, valid, now)
	}
	if _, valid := Verify([]byte(strings.Repeat("x", 32)), value, now); valid {
		t.Fatal("Verify accepted a token signed with another key")
	}
	if _, valid := Verify(key, value, now.Add(MaxAge+time.Second)); valid {
		t.Fatal("Verify accepted an expired token")
	}
}
