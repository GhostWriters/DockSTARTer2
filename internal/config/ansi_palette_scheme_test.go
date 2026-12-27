package config

import "testing"

const (
	base24Scheme = `system: "base24"
name: "Alucard"
author: "Someone"
description: "Alucard Classic"
variant: "light"
palette:
  base00: "#fffbeb"
  base08: "#cb3a2a"
  base0B: "#14710a"
  base12: "#d74c3d"
`
	originalScheme = `scheme: "Default (Dark)"
author: "Someone (https://example.com)"
base00: "181818"
base08: ab4642
base0A: f7ca88
base0F: "a16946"
`
)

func TestParseBase16SchemeMeta(t *testing.T) {
	for _, tt := range []struct {
		data string
		want Base16SchemeMeta
	}{
		{base24Scheme, Base16SchemeMeta{Name: "Alucard", Slug: "alucard", System: "base24", Author: "Someone", Description: "Alucard Classic", Variant: "light"}},
		{originalScheme, Base16SchemeMeta{Name: "Default (Dark)", Slug: "default-dark", System: "base16", Author: "Someone (https://example.com)"}},
		{"slug: mocha\nbase00: \"111111\"\n", Base16SchemeMeta{Name: "mocha", Slug: "mocha", System: "base16"}},
	} {
		if got, err := ParseBase16SchemeMeta([]byte(tt.data)); err != nil || got != tt.want {
			t.Errorf("ParseBase16SchemeMeta(%q) = %+v, %v; want %+v", tt.data, got, err, tt.want)
		}
	}
}

func TestParseBase16Scheme(t *testing.T) {
	for _, tt := range []struct {
		data string
		want AnsiElementColors
	}{
		{base24Scheme, AnsiElementColors{Base00: "#fffbeb", Base08: "#cb3a2a", Base0B: "#14710a", Base12: "#d74c3d", Base14: "#14710a"}},
		{originalScheme, AnsiElementColors{Base00: "#181818", Base08: "#ab4642", Base0A: "#f7ca88", Base0F: "#a16946", Base12: "#ab4642", Base13: "#f7ca88"}},
	} {
		if got, err := ParseBase16Scheme([]byte(tt.data)); err != nil || got != tt.want {
			t.Errorf("ParseBase16Scheme(%q) = %+v, %v; want %+v", tt.data, got, err, tt.want)
		}
	}
	for _, data := range []string{"", "name: x\n", "palette: [\n"} {
		if got, err := ParseBase16Scheme([]byte(data)); err == nil {
			t.Errorf("ParseBase16Scheme(%q) = %+v, want an error", data, got)
		}
	}
}

func TestAnsiSlots(t *testing.T) {
	var c AnsiElementColors
	for _, slot := range AnsiSlots {
		color := slot.In(&c)
		if *color != "" {
			t.Errorf("%s is the same color as %s", slot.Name, *color)
		}
		*color = slot.Name
		for _, name := range []string{slot.Name, slot.ANSI} {
			if found, ok := FindAnsiSlot(name); name != "" && (!ok || found.Name != slot.Name) {
				t.Errorf("FindAnsiSlot(%q) = %q, %v", name, found.Name, ok)
			}
		}
	}
	if len(AnsiSlots) != 24 {
		t.Errorf("%d colors, want 24", len(AnsiSlots))
	}
	for _, name := range []string{"", "base18", "orange"} {
		if slot, ok := FindAnsiSlot(name); ok {
			t.Errorf("FindAnsiSlot(%q) = %q, want none", name, slot.Name)
		}
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Default (Dark)": "default-dark",
		"Rosé Pine":      "rose-pine",
		"3024":           "3024",
	} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
