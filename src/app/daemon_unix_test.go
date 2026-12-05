//go:build !windows

package app

import (
	"reflect"
	"testing"
)

func TestFilterDaemonFlag(t *testing.T) {
	got := filterDaemonFlag([]string{"--config", "/etc/casman", "--daemon", "--port=8080", "--daemon=false", "--daemon", "true"})
	want := []string{"--config", "/etc/casman", "--port=8080"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filterDaemonFlag() = %#v, want %#v", got, want)
	}
}

func TestDaemonFlagOverridesConfig(t *testing.T) {
	tests := []struct {
		name    string
		flagSet bool
		flag    bool
		config  bool
		want    bool
	}{
		{name: "default foreground", want: false},
		{name: "config enables", config: true, want: true},
		{name: "flag enables", flagSet: true, flag: true, want: true},
		{name: "flag disables config", flagSet: true, flag: false, config: true, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := daemonRequested(test.flagSet, test.flag, test.config); got != test.want {
				t.Fatalf("daemonRequested() = %t, want %t", got, test.want)
			}
		})
	}
}
