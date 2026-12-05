package theme

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestColorAndEmojiPreferences(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "xterm-256color")
	if ColorEnabled("no") || EmojiEnabled() {
		t.Fatal("explicit no enabled color or NO_COLOR enabled emoji")
	}
	if ColorEnabled("auto") || EmojiEnabled() {
		t.Fatal("auto ignored NO_COLOR")
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if ColorEnabled("auto") || EmojiEnabled() {
		t.Fatal("auto enabled color or emoji for TERM=dumb")
	}
}

func TestEmojiPreferenceIsIndependentOfColor(t *testing.T) {
	if !emojiEnabledFor(false, "xterm-256color", true) {
		t.Fatal("emoji disabled on a normal terminal when color is off")
	}
	if emojiEnabledFor(false, "dumb", true) || emojiEnabledFor(false, "xterm-256color", false) {
		t.Fatal("emoji enabled for dumb terminal or redirected output")
	}
	if emojiEnabledFor(true, "xterm-256color", true) {
		t.Fatal("NO_COLOR did not disable emoji")
	}
}

func TestEmojiExplicitPreferenceDoesNotOverrideNoColorOrTerminalSafety(t *testing.T) {
	for _, test := range []struct {
		name      string
		value     string
		set       bool
		noColor   bool
		terminal  string
		stdoutTTY bool
		want      bool
	}{
		{name: "no color overrides explicit true", value: "true", set: true, noColor: true, terminal: "xterm-256color", stdoutTTY: true},
		{name: "explicit false disables", value: "false", set: true, terminal: "xterm-256color", stdoutTTY: true},
		{name: "term dumb always disables", value: "true", set: true, terminal: "dumb", stdoutTTY: true},
		{name: "pipe always disables", value: "true", set: true, terminal: "xterm-256color"},
		{name: "unset respects no color", noColor: true, terminal: "xterm-256color", stdoutTTY: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := emojiEnabledForPreference(test.value, test.set, test.noColor, test.terminal, test.stdoutTTY); got != test.want {
				t.Fatalf("emojiEnabledForPreference() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestColorEnabledNeverColorsPipedOutput(t *testing.T) {
	for _, test := range []struct {
		name       string
		preference string
		cli        bool
		noColor    bool
		terminal   string
		stdoutTTY  bool
		want       bool
	}{
		{name: "no color overrides CLI yes", preference: "yes", cli: true, noColor: true, terminal: "dumb", stdoutTTY: true},
		{name: "environment yes cannot override dumb terminal", preference: "yes", terminal: "dumb", stdoutTTY: true, want: false},
		{name: "no color overrides environment yes", preference: "yes", noColor: true, terminal: "xterm-256color", stdoutTTY: true},
		{name: "yes on pipe stays plain", preference: "yes", cli: true, terminal: "xterm-256color", want: false},
		{name: "no stays plain on terminal", preference: "no", terminal: "xterm-256color", stdoutTTY: true, want: false},
		{name: "auto enables on terminal", preference: "auto", terminal: "xterm-256color", stdoutTTY: true, want: true},
		{name: "auto respects nonempty no color", preference: "auto", noColor: true, terminal: "xterm-256color", stdoutTTY: true, want: false},
		{name: "empty no color does not disable auto", preference: "auto", terminal: "xterm-256color", stdoutTTY: true, want: true},
		{name: "auto respects dumb terminal", preference: "auto", terminal: "dumb", stdoutTTY: true, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := colorEnabledFor(test.preference, test.cli, test.noColor, test.terminal, test.stdoutTTY); got != test.want {
				t.Fatalf("colorEnabled() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestGetPalette(t *testing.T) {
	if got := GetPalette(ThemeLight); got != ThemePaletteLight {
		t.Errorf("GetPalette(light) = %+v, want %+v", got, ThemePaletteLight)
	}
	if got := GetPalette(ThemeDark); got != ThemePaletteDark {
		t.Errorf("GetPalette(dark) = %+v, want %+v", got, ThemePaletteDark)
	}
	if got := GetPalette(ThemeAuto); got != ThemePaletteDark {
		t.Errorf("GetPalette(auto) = %+v, want dark (default)", got)
	}
	if got := GetPalette("unknown"); got != ThemePaletteDark {
		t.Errorf("GetPalette(unknown) = %+v, want dark (default)", got)
	}
}

func TestGetTerminalPalette(t *testing.T) {
	if got := GetTerminalPalette(ThemeDark); got != TerminalPaletteDark {
		t.Errorf("GetTerminalPalette(dark) = %+v, want %+v", got, TerminalPaletteDark)
	}
	if got := GetTerminalPalette(ThemeLight); got != TerminalPaletteLight {
		t.Errorf("GetTerminalPalette(light) = %+v, want %+v", got, TerminalPaletteLight)
	}
}

func TestCSSVariables(t *testing.T) {
	css := ThemePaletteDark.CSSVariables()
	if css == "" {
		t.Fatal("expected non-empty CSS")
	}
	for _, want := range []string{
		"--color-bg: " + ThemePaletteDark.Background,
		"--color-text: " + ThemePaletteDark.Foreground,
		"--color-primary: " + ThemePaletteDark.Primary,
		"--color-error: " + ThemePaletteDark.Error,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSSVariables missing %q", want)
		}
	}
}

func TestAccentCSSDerivesAccessibleThemeColors(t *testing.T) {
	if AccentCSS("invalid") != "" || ValidAccent("#abc") || !ValidAccent("#12AbEF") {
		t.Fatal("accent validation did not enforce #RRGGBB")
	}
	css := AccentCSS("#336699")
	if !strings.Contains(css, ":root {") || !strings.Contains(css, "html.theme-light") || !strings.Contains(css, "html.theme-auto") {
		t.Fatalf("accent rules are missing a theme: %s", css)
	}
	dark := contrastAdjusted(0x33, 0x66, 0x99, 40, 42, 54, true)
	light := contrastAdjusted(0x33, 0x66, 0x99, 255, 255, 255, false)
	if accentContrastRatio(dark[0], dark[1], dark[2], 40, 42, 54) < 4.5 || accentContrastRatio(light[0], light[1], light[2], 255, 255, 255) < 4.5 {
		t.Fatalf("derived colors do not meet 4.5:1 contrast: dark=%v light=%v", dark, light)
	}
}

func TestPaletteTextContrastMeetsWCAGAA(t *testing.T) {
	for _, test := range []struct {
		name    string
		palette ThemePalette
	}{
		{name: "dark", palette: ThemePaletteDark},
		{name: "light", palette: ThemePaletteLight},
	} {
		t.Run(test.name, func(t *testing.T) {
			textRoles := map[string]string{
				"foreground": test.palette.Foreground,
				"muted":      test.palette.Muted,
			}
			surfaces := map[string]string{
				"background":  test.palette.Background,
				"surface":     test.palette.Surface,
				"surface_alt": test.palette.SurfaceAlt,
			}
			for role, color := range textRoles {
				for surface, background := range surfaces {
					ratio, err := contrastRatio(color, background)
					if err != nil {
						t.Fatalf("contrast ratio for %s on %s: %v", role, surface, err)
					}
					if ratio < 4.5 {
						t.Errorf("%s color %s on %s %s has contrast ratio %.2f:1, want at least 4.5:1", role, color, surface, background, ratio)
					}
				}
			}
		})
	}
}

func contrastRatio(first, second string) (float64, error) {
	firstLuminance, err := relativeLuminance(first)
	if err != nil {
		return 0, fmt.Errorf("first color: %w", err)
	}
	secondLuminance, err := relativeLuminance(second)
	if err != nil {
		return 0, fmt.Errorf("second color: %w", err)
	}
	if firstLuminance < secondLuminance {
		firstLuminance, secondLuminance = secondLuminance, firstLuminance
	}
	return (firstLuminance + 0.05) / (secondLuminance + 0.05), nil
}

func relativeLuminance(color string) (float64, error) {
	if len(color) != 7 || color[0] != '#' {
		return 0, fmt.Errorf("color %q must use #RRGGBB format", color)
	}
	channels := [3]float64{}
	for i, offset := range []int{1, 3, 5} {
		value, err := strconv.ParseUint(color[offset:offset+2], 16, 8)
		if err != nil {
			return 0, fmt.Errorf("parse color %q channel: %w", color, err)
		}
		channel := float64(value) / 255
		if channel <= 0.04045 {
			channels[i] = channel / 12.92
		} else {
			channels[i] = math.Pow((channel+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*channels[0] + 0.7152*channels[1] + 0.0722*channels[2], nil
}
