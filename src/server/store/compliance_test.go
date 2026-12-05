package store

import (
	"database/sql"
	"strings"
	"testing"
	"time"
)

func TestOwnerDataByPrefixAndDeleteOwnerData(t *testing.T) {
	db := newTestDB(t)
	now := time.Now().UTC().Unix()
	if err := db.CreateTokenOwner(TokenOwner{ID: "owner-opaque", CreatedAt: now, Token: APIToken{ID: "token-1", Hash: "stored-hash", Prefix: "own-public", Last4: "last", Encrypted: "cipher"}}); err != nil {
		t.Fatal(err)
	}
	owner, err := db.OwnerDataByTokenPrefix("own-public")
	if err != nil || owner.ID != "owner-opaque" || len(owner.Tokens) != 1 {
		t.Fatalf("OwnerDataByTokenPrefix() = %#v, %v", owner, err)
	}
	deleted, anonymized, err := db.DeleteOwnerData(owner.ID)
	if err != nil || deleted != 2 || anonymized != 0 {
		t.Fatalf("DeleteOwnerData() = (%d, %d, %v), want (2, 0, nil)", deleted, anonymized, err)
	}
	if _, err := db.OwnerDataByTokenPrefix("own-public"); err != sql.ErrNoRows {
		t.Fatalf("lookup after delete error = %v, want sql.ErrNoRows", err)
	}
}

func TestSecurityReportCountDoesNotRequireOptionalSchema(t *testing.T) {
	db := newTestDB(t)
	count, err := db.SecurityReportCount()
	if err != nil || count != 0 {
		t.Fatalf("SecurityReportCount() = (%d, %v), want (0, nil)", count, err)
	}
}

func TestLinkedTokenRevocationUsesMaintenanceSource(t *testing.T) {
	db := newTestDB(t)
	now := time.Now().UTC()
	owner := TokenOwner{ID: "owner-revoke", CreatedAt: now.Unix(), Token: APIToken{ID: "primary-revoke", Hash: "primary-hash", Prefix: "own-primary", Last4: "last", Encrypted: "cipher"}}
	if err := db.CreateTokenOwner(owner); err != nil {
		t.Fatal(err)
	}
	linked := APIToken{ID: "linked-revoke", OwnerID: owner.ID, Scope: "read", Name: "reader", Hash: "linked-hash", Prefix: "own-linked", Last4: "tail", Encrypted: "cipher", CreatedAt: now.Unix()}
	if err := db.CreateLinkedToken(linked, 5); err != nil {
		t.Fatal(err)
	}
	if err := db.RevokeLinkedTokenWithAudit(owner.ID, linked.ID, now, AuditMetadata{Source: "cli", ActorType: "operator"}); err != nil {
		t.Fatal(err)
	}
	entries, err := db.GetAuditLogs(10, 0)
	if err != nil || len(entries) == 0 {
		t.Fatalf("GetAuditLogs() = (%d entries, %v)", len(entries), err)
	}
	for _, entry := range entries {
		if entry["action"] == "token.revoked" {
			if !strings.Contains(entry["details"].(string), `"source":"cli"`) {
				t.Fatalf("revocation entry = %#v", entry)
			}
			return
		}
	}
	t.Fatal("token.revoked event missing")
}
