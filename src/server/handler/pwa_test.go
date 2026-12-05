package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstallInstructionsAndActionAreLimitedToHelpPage(t *testing.T) {
	h := newTestHandlers(t)
	home := httptest.NewRecorder()
	h.Home(home, httptest.NewRequest(http.MethodGet, "https://example.com/", nil))
	if home.Code != http.StatusOK {
		t.Fatalf("home status = %d, want %d", home.Code, http.StatusOK)
	}
	if strings.Contains(home.Body.String(), `data-install-action`) || strings.Contains(home.Body.String(), "Install app") {
		t.Fatal("homepage must not advertise installation")
	}

	help := httptest.NewRecorder()
	h.ServerPage(help, httptest.NewRequest(http.MethodGet, "https://example.com/server/help", nil))
	if help.Code != http.StatusOK {
		t.Fatalf("help status = %d, want %d", help.Code, http.StatusOK)
	}
	body := help.Body.String()
	sectionStart := strings.Index(body, `id="install"`)
	moreHelpStart := strings.Index(body, `id="more-help-heading"`)
	if sectionStart < 0 || moreHelpStart < 0 || sectionStart >= moreHelpStart {
		t.Fatal("install instructions must be rendered before the More help card")
	}
	sectionEnd := strings.Index(body[sectionStart:], `</section>`)
	if sectionEnd < 0 {
		t.Fatal("install section is not closed")
	}
	section := body[sectionStart : sectionStart+sectionEnd]
	if !strings.Contains(section, `data-install-action hidden`) || !strings.Contains(section, "Chrome and Edge") || !strings.Contains(section, "Firefox on desktop") {
		t.Fatal("help page must render static browser instructions and a hidden install action")
	}
}
