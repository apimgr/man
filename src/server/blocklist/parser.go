package blocklist

import (
	"bufio"
	"fmt"
	"net/netip"
	"strings"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

type SourceType string

const (
	SourceIP     SourceType = "ip"
	SourceDomain SourceType = "domain"
)

type Format string

const (
	FormatAuto  Format = "auto"
	FormatPlain Format = "plain"
	FormatCIDR  Format = "cidr"
	FormatHosts Format = "hosts"
)

type Entries struct {
	IPs     []netip.Prefix
	Domains []string
	Skipped int
}

var excludedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("::/128"), netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
}

func Parse(data []byte, kind SourceType, format Format, trusted []netip.Prefix) (Entries, error) {
	if kind != SourceIP && kind != SourceDomain {
		return Entries{}, fmt.Errorf("unsupported source type %q", kind)
	}
	if format == "" {
		format = FormatAuto
	}
	if format != FormatAuto && format != FormatPlain && format != FormatCIDR && format != FormatHosts {
		return Entries{}, fmt.Errorf("unsupported source format %q", format)
	}
	if format == FormatCIDR || format == FormatHosts {
		if kind != SourceIP {
			return Entries{}, fmt.Errorf("format %q requires an IP source", format)
		}
	}
	var result Entries
	seenIPs := make(map[netip.Prefix]struct{})
	seenDomains := make(map[string]struct{})
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if kind == SourceIP {
			prefix, skipped, err := parseIPLine(line, format, trusted)
			if err != nil {
				result.Skipped++
				continue
			}
			if skipped {
				result.Skipped++
				continue
			}
			if _, ok := seenIPs[prefix]; ok {
				continue
			}
			seenIPs[prefix] = struct{}{}
			result.IPs = append(result.IPs, prefix)
			continue
		}
		domain, err := parseDomainLine(line)
		if err != nil {
			result.Skipped++
			continue
		}
		if _, ok := seenDomains[domain]; ok {
			continue
		}
		seenDomains[domain] = struct{}{}
		result.Domains = append(result.Domains, domain)
	}
	if err := scanner.Err(); err != nil {
		return Entries{}, fmt.Errorf("read blocklist entries: %w", err)
	}
	count := len(result.IPs) + len(result.Domains)
	if count == 0 {
		return result, fmt.Errorf("blocklist has no valid %s entries", kind)
	}
	return result, nil
}

func parseIPLine(line string, format Format, trusted []netip.Prefix) (netip.Prefix, bool, error) {
	line = stripListComment(line)
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return netip.Prefix{}, false, fmt.Errorf("empty IP entry")
	}
	selected := format
	if selected == FormatAuto {
		selected = FormatPlain
		if len(fields) > 1 {
			if _, err := netip.ParseAddr(fields[0]); err == nil {
				if _, nextErr := netip.ParseAddr(fields[1]); nextErr != nil {
					selected = FormatHosts
				}
			}
		}
	}
	if selected == FormatHosts {
		address, err := netip.ParseAddr(fields[0])
		if err != nil || len(fields) > 1 && strings.Contains(fields[0], "/") {
			return netip.Prefix{}, false, fmt.Errorf("invalid hosts address")
		}
		prefix := netip.PrefixFrom(address.Unmap(), address.Unmap().BitLen())
		return prefix, overlapsExcluded(prefix, trusted), nil
	}
	field := fields[0]
	prefix, err := netip.ParsePrefix(field)
	if err != nil {
		address, addressErr := netip.ParseAddr(field)
		if addressErr != nil {
			return netip.Prefix{}, false, fmt.Errorf("invalid IP entry")
		}
		address = address.Unmap()
		prefix = netip.PrefixFrom(address, address.BitLen())
	}
	if !prefix.IsValid() {
		return netip.Prefix{}, false, fmt.Errorf("invalid IP prefix")
	}
	prefix = prefix.Masked()
	return prefix, overlapsExcluded(prefix, trusted), nil
}

func parseDomainLine(line string) (string, error) {
	fields := strings.Fields(stripListComment(line))
	if len(fields) == 0 {
		return "", fmt.Errorf("empty domain entry")
	}
	value := strings.TrimSuffix(strings.ToLower(fields[0]), ".")
	wildcard := strings.HasPrefix(value, "*.")
	if wildcard {
		value = strings.TrimPrefix(value, "*.")
	}
	ascii, err := idna.Lookup.ToASCII(value)
	if err != nil || len(ascii) == 0 || len(ascii) > 253 {
		return "", fmt.Errorf("invalid domain")
	}
	for _, label := range strings.Split(ascii, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("invalid domain")
		}
		for _, char := range label {
			if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
				return "", fmt.Errorf("invalid domain")
			}
		}
	}
	if wildcard {
		publicSuffix, _ := publicsuffix.PublicSuffix(ascii)
		if ascii == publicSuffix {
			return "", fmt.Errorf("wildcard domain cannot be a public suffix")
		}
		return "*." + ascii, nil
	}
	return ascii, nil
}

func stripListComment(line string) string {
	for index, char := range line {
		if char == '#' || char == ';' {
			return strings.TrimSpace(line[:index])
		}
	}
	return strings.TrimSpace(line)
}

func overlapsExcluded(candidate netip.Prefix, trusted []netip.Prefix) bool {
	for _, excluded := range excludedPrefixes {
		if prefixesOverlap(candidate, excluded) {
			return true
		}
	}
	for _, excluded := range trusted {
		if excluded.IsValid() && prefixesOverlap(candidate, excluded) {
			return true
		}
	}
	return false
}

func prefixesOverlap(left, right netip.Prefix) bool {
	if !left.IsValid() || !right.IsValid() || left.Addr().Is4() != right.Addr().Is4() {
		return false
	}
	return left.Contains(right.Addr()) || right.Contains(left.Addr())
}
