// Package theme provides project-wide theme definitions for casman.
// These colors are the single source of truth used across Web, TUI, CLI, and GUI.
// See AI.md PART 16 for details.
package theme

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"golang.org/x/term"
)

// ValidAccent reports whether value is a CSS #RRGGBB color.
func ValidAccent(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(value[1:], 16, 24)
	return err == nil
}

// AccentCSS returns the per-theme primary color and translucent background.
func AccentCSS(value string) string {
	if !ValidAccent(value) {
		return ""
	}
	r, _ := strconv.ParseUint(value[1:3], 16, 8)
	g, _ := strconv.ParseUint(value[3:5], 16, 8)
	b, _ := strconv.ParseUint(value[5:7], 16, 8)
	dark := contrastAdjusted(r, g, b, 40, 42, 54, true)
	light := contrastAdjusted(r, g, b, 255, 255, 255, false)
	return fmt.Sprintf(`:root { --color-primary: #%02x%02x%02x; --color-primary-bg: rgb(%d %d %d / 0.15); }
html.theme-light { --color-primary: #%02x%02x%02x; --color-primary-bg: rgb(%d %d %d / 0.12); }
@media (prefers-color-scheme: light) { html.theme-auto { --color-primary: #%02x%02x%02x; --color-primary-bg: rgb(%d %d %d / 0.12); } }
@media (prefers-color-scheme: dark) { html.theme-auto { --color-primary: #%02x%02x%02x; --color-primary-bg: rgb(%d %d %d / 0.15); } }`,
		dark[0], dark[1], dark[2], dark[0], dark[1], dark[2],
		light[0], light[1], light[2], light[0], light[1], light[2],
		light[0], light[1], light[2], light[0], light[1], light[2],
		dark[0], dark[1], dark[2], dark[0], dark[1], dark[2])
}

func contrastAdjusted(r, g, b, br, bg, bb uint64, lighten bool) [3]uint64 {
	if accentContrastRatio(r, g, b, br, bg, bb) >= 4.5 {
		return [3]uint64{r, g, b}
	}
	h, s, l := rgbToHSL(float64(r)/255, float64(g)/255, float64(b)/255)
	for step := 1; step <= 100; step++ {
		candidateL := l + float64(step)/100
		if !lighten {
			candidateL = l - float64(step)/100
		}
		if candidateL < 0 || candidateL > 1 {
			break
		}
		cr, cg, cb := hslToRGB(h, s, candidateL)
		values := [3]uint64{uint64(math.Round(cr * 255)), uint64(math.Round(cg * 255)), uint64(math.Round(cb * 255))}
		if accentContrastRatio(values[0], values[1], values[2], br, bg, bb) >= 4.5 {
			return values
		}
	}
	return [3]uint64{r, g, b}
}

func accentContrastRatio(r, g, b, br, bg, bb uint64) float64 {
	a := luminance(r, g, b)
	z := luminance(br, bg, bb)
	if a < z {
		a, z = z, a
	}
	return (a + 0.05) / (z + 0.05)
}

func luminance(r, g, b uint64) float64 {
	channel := func(value uint64) float64 {
		v := float64(value) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(b)
}

func rgbToHSL(r, g, b float64) (float64, float64, float64) {
	max, min := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l := (max + min) / 2
	if max == min {
		return 0, 0, l
	}
	d := max - min
	s := d / (1 - math.Abs(2*l-1))
	var h float64
	switch max {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, l
}

func hslToRGB(h, s, l float64) (float64, float64, float64) {
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	return r + m, g + m, b + m
}

// ThemePalette defines the color scheme for the application.
type ThemePalette struct {
	Background string `json:"background"`
	Foreground string `json:"foreground"`
	Primary    string `json:"primary"`
	Secondary  string `json:"secondary"`
	Accent     string `json:"accent"`
	Success    string `json:"success"`
	Warning    string `json:"warning"`
	Error      string `json:"error"`
	Info       string `json:"info"`
	Surface    string `json:"surface"`
	SurfaceAlt string `json:"surface_alt"`
	Border     string `json:"border"`
	Muted      string `json:"muted"`
}

// TerminalPalette maps semantic colors to ANSI 16-color indices.
type TerminalPalette struct {
	Foreground string `json:"foreground"`
	Muted      string `json:"muted"`
	Primary    string `json:"primary"`
	Success    string `json:"success"`
	Warning    string `json:"warning"`
	Error      string `json:"error"`
	Info       string `json:"info"`
	Border     string `json:"border"`
}

var TerminalPaletteDark = TerminalPalette{
	Foreground: "15", Muted: "7", Primary: "13", Success: "10",
	Warning: "11", Error: "9", Info: "12", Border: "13",
}

var TerminalPaletteLight = TerminalPalette{
	Foreground: "0", Muted: "8", Primary: "4", Success: "2",
	Warning: "3", Error: "1", Info: "4", Border: "4",
}

// ThemePaletteDark is the dark theme color palette (default).
var ThemePaletteDark = ThemePalette{
	Background: "#282a36",
	Foreground: "#f8f8f2",
	Primary:    "#e0c7ff",
	Secondary:  "#50fa7b",
	Accent:     "#ffb3d9",
	Success:    "#50fa7b",
	Warning:    "#ffb86c",
	Error:      "#ffb3b3",
	Info:       "#8be9fd",
	Surface:    "#2b2d3a",
	SurfaceAlt: "#21222c",
	Border:     "#959bad",
	Muted:      "#b8c0e0",
}

// ThemePaletteLight is the light theme color palette.
var ThemePaletteLight = ThemePalette{
	Background: "#ffffff",
	Foreground: "#1f2328",
	Primary:    "#0969da",
	Secondary:  "#1a7f37",
	Accent:     "#8250df",
	Success:    "#1a7f37",
	Warning:    "#9a6700",
	Error:      "#d1242f",
	Info:       "#0969da",
	Surface:    "#ffffff",
	SurfaceAlt: "#f6f8fa",
	Border:     "#818b98",
	Muted:      "#59636e",
}

// ThemeName represents a theme name.
type ThemeName string

const (
	// ThemeDark is the dark theme.
	ThemeDark ThemeName = "dark"
	// ThemeLight is the light theme.
	ThemeLight ThemeName = "light"
	// ThemeAuto follows system preference.
	ThemeAuto ThemeName = "auto"
)

// GetPalette returns the palette for the given theme name.
func GetPalette(name ThemeName) ThemePalette {
	switch name {
	case ThemeLight:
		return ThemePaletteLight
	default:
		return ThemePaletteDark
	}
}

// GetTerminalPalette returns ANSI-safe theme colors for terminal interfaces.
func GetTerminalPalette(name ThemeName) TerminalPalette {
	if name == ThemeLight {
		return TerminalPaletteLight
	}
	return TerminalPaletteDark
}

// ColorEnabled applies the CLI color preference and terminal safety rules.
func ColorEnabled(preference string) bool {
	return colorEnabled(preference, false)
}

// ColorEnabledCLI applies an explicit command-line override, including the
// documented --color=yes exception for TERM=dumb.
func ColorEnabledCLI(preference string) bool {
	return colorEnabled(preference, true)
}

func colorEnabled(preference string, cliOverride bool) bool {
	return colorEnabledFor(preference, cliOverride, os.Getenv("NO_COLOR") != "", os.Getenv("TERM"), term.IsTerminal(int(os.Stdout.Fd())))
}

func colorEnabledFor(preference string, cliOverride, noColor bool, terminal string, stdoutIsTerminal bool) bool {
	if noColor {
		return false
	}
	if !stdoutIsTerminal {
		return false
	}
	if preference == "no" {
		return false
	}
	if terminal == "dumb" {
		return cliOverride && preference == "yes"
	}
	if preference == "yes" {
		return true
	}
	return !noColor && preference == "auto"
}

// EmojiEnabled controls decorative emoji independently from ANSI color.
func EmojiEnabled() bool {
	return EmojiEnabledWithPreference(strings.TrimSpace(os.Getenv("CASMAN_OUTPUT_EMOJI")), strings.TrimSpace(os.Getenv("CASMAN_OUTPUT_EMOJI")) != "")
}

func EmojiEnabledWithPreference(preference string, set bool) bool {
	terminal := os.Getenv("TERM")
	stdoutIsTerminal := term.IsTerminal(int(os.Stdout.Fd()))
	return emojiEnabledForPreference(preference, set, os.Getenv("NO_COLOR") != "", terminal, stdoutIsTerminal)
}

func emojiEnabledForPreference(preference string, set, noColor bool, terminal string, stdoutIsTerminal bool) bool {
	if noColor {
		return false
	}
	if !stdoutIsTerminal || terminal == "dumb" {
		return false
	}
	if set {
		switch strings.ToLower(strings.TrimSpace(preference)) {
		case "true", "yes", "on", "1":
			return true
		case "false", "no", "off", "0":
			return false
		}
	}
	return emojiEnabledFor(noColor, terminal, stdoutIsTerminal)
}

func emojiEnabledFor(noColor bool, terminal string, stdoutIsTerminal bool) bool {
	return stdoutIsTerminal && terminal != "dumb" && !noColor
}

// CSSVariables returns CSS custom properties for the palette.
func (p ThemePalette) CSSVariables() string {
	return `
  --color-bg: ` + p.Background + `;
  --color-text: ` + p.Foreground + `;
	--color-bg-card: ` + p.Surface + `;
	--color-bg-secondary: ` + p.SurfaceAlt + `;
  --color-primary: ` + p.Primary + `;
  --color-secondary: ` + p.Secondary + `;
  --color-accent: ` + p.Accent + `;
  --color-success: ` + p.Success + `;
  --color-warning: ` + p.Warning + `;
  --color-error: ` + p.Error + `;
  --color-info: ` + p.Info + `;
  --color-border: ` + p.Border + `;
  --color-muted: ` + p.Muted + `;
`
}
