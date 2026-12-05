package blocklist

import (
	"net/netip"
	"reflect"
	"testing"
)

func TestParseIPListFiltersUnsafeRangesAndCountsInvalidEntries(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")}
	got, err := Parse([]byte("# comment\n203.0.113.7\n198.51.100.8\n10.1.2.3\nnot-an-ip\n203.0.113.7 ; duplicate\n"), SourceIP, FormatPlain, trusted)
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32")}
	if !reflect.DeepEqual(got.IPs, want) {
		t.Fatalf("IPs = %v, want %v", got.IPs, want)
	}
	if got.Skipped != 3 {
		t.Fatalf("Skipped = %d, want 3", got.Skipped)
	}
}

func TestParseHostsLayoutKeepsPublicAddressOnly(t *testing.T) {
	got, err := Parse([]byte("203.0.113.7 bad.example.test alias.example.test\n127.0.0.1 localhost\n2001:db8::7 node.example.test\n"), SourceIP, FormatHosts, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32"), netip.MustParsePrefix("2001:db8::7/128")}
	if !reflect.DeepEqual(got.IPs, want) || got.Skipped != 1 {
		t.Fatalf("entries = %+v, want IPs %v and one skipped row", got, want)
	}
}

func TestParseDomainListNormalizesIDNAAndRejectsPublicSuffixWildcard(t *testing.T) {
	got, err := Parse([]byte("EXAMPLE.COM. # comment\n*.example.com\n*.com\n*.co.uk\nhttps://bad.example/path\n"), SourceDomain, FormatAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"example.com", "*.example.com"}
	if !reflect.DeepEqual(got.Domains, want) {
		t.Fatalf("Domains = %v, want %v", got.Domains, want)
	}
	if got.Skipped != 3 {
		t.Fatalf("Skipped = %d, want 3", got.Skipped)
	}
}

func TestParseRejectsEmptyValidSetAndInvalidFormatPair(t *testing.T) {
	if _, err := Parse([]byte("not-an-ip\n"), SourceIP, FormatAuto, nil); err == nil {
		t.Fatal("all-invalid source was accepted")
	}
	if _, err := Parse([]byte("example.com\n"), SourceDomain, FormatHosts, nil); err == nil {
		t.Fatal("hosts format was accepted for a domain source")
	}
}
