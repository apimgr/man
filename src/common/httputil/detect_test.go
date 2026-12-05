package httputil

import (
	"net/http/httptest"
	"testing"
)

func TestClientDetection(t *testing.T) {
	tests := []struct {
		name           string
		userAgent      string
		ourCLI         bool
		textBrowser    bool
		httpTool       bool
		nonInteractive bool
	}{
		{name: "our CLI", userAgent: "casman-cli/1.2.3", ourCLI: true},
		{name: "lynx", userAgent: "Lynx/2.9", textBrowser: true},
		{name: "links", userAgent: "Links (2.29; Linux)", textBrowser: true},
		{name: "curl", userAgent: "curl/8.0", httpTool: true, nonInteractive: true},
		{name: "Python requests", userAgent: "python-requests/2.32", httpTool: true, nonInteractive: true},
		{name: "empty user agent defaults to browser", httpTool: false},
		{name: "browser", userAgent: "Mozilla/5.0"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/", nil)
			request.Header.Set("User-Agent", test.userAgent)
			if got := IsOurCLIClient(request); got != test.ourCLI {
				t.Errorf("IsOurCLIClient() = %t, want %t", got, test.ourCLI)
			}
			if got := IsTextBrowser(request); got != test.textBrowser {
				t.Errorf("IsTextBrowser() = %t, want %t", got, test.textBrowser)
			}
			if got := IsHTTPTool(request); got != test.httpTool {
				t.Errorf("IsHTTPTool() = %t, want %t", got, test.httpTool)
			}
			if got := IsNonInteractiveClient(request); got != test.nonInteractive {
				t.Errorf("IsNonInteractiveClient() = %t, want %t", got, test.nonInteractive)
			}
		})
	}
}

func TestAcceptsMediaType(t *testing.T) {
	for _, test := range []struct {
		accept   string
		expected string
		want     bool
	}{
		{accept: "application/json", expected: "application/json", want: true},
		{accept: "text/plain, application/json; charset=utf-8", expected: "application/json", want: true},
		{accept: "application/json;q=0", expected: "application/json"},
		{accept: "application/json;q=1.1", expected: "application/json"},
		{accept: "application/jsonp", expected: "application/json"},
		{accept: "application/*", expected: "application/json"},
		{accept: "*/*", expected: "application/json"},
	} {
		if got := AcceptsMediaType(test.accept, test.expected); got != test.want {
			t.Errorf("AcceptsMediaType(%q, %q) = %t, want %t", test.accept, test.expected, got, test.want)
		}
	}
}

func TestRequestAcceptsMediaTypeCombinesHeaderFields(t *testing.T) {
	request := httptest.NewRequest("GET", "/", nil)
	request.Header.Add("Accept", "text/plain")
	request.Header.Add("Accept", "application/json; charset=utf-8")
	if !RequestAcceptsMediaType(request, "application/json") {
		t.Fatal("media type in the second Accept field was not recognized")
	}
}
