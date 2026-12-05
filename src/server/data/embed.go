// Package data provides embedded man page data.
package data

import (
	"embed"
	"strings"
)

// ManPagesDB is the embedded SQLite database containing all man pages.
// This is populated at build time by the loader tool.
//
//go:embed manpages.db
var ManPagesDB []byte

// licenseTextFiles contains the exact third-party license notices used by the embedded catalog.
//
//go:embed licenses/*.txt
var licenseTextFiles embed.FS

// LicenseText returns the bundled text for an SPDX identifier, if available.
func LicenseText(identifier string) (string, bool) {
	if identifier == "" || strings.ContainsAny(identifier, `/\\`) || strings.Contains(identifier, "..") {
		return "", false
	}

	content, err := licenseTextFiles.ReadFile("licenses/" + identifier + ".txt")
	if err != nil {
		return "", false
	}
	return string(content), true
}
