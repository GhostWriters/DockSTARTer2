package config

// migrateToAppearance moves the settings of older config file layouts into every
// connection type's [appearance.<type>] table: those of [ui], when there is no
// [appearance] table, and each connection type's [ansi_palette.<type>] table (into
// [appearance.<type>.ansi_palette]). panel_local becomes local's panel, and
// panel_remote that of ssh and web. A setting a connection type's table already has
// is left alone.
func migrateToAppearance(raw map[string]any, conf *AppConfig) {
	appearance, _ := raw["appearance"].(map[string]any)

	var shared map[string]any
	if appearance == nil {
		shared, _ = raw["ui"].(map[string]any)
	}
	for _, ct := range ConnTypes {
		block, _ := appearance[ct].(map[string]any)
		settings := map[string]any{}
		for k, v := range shared {
			if _, isTable := v.(map[string]any); isTable {
				continue
			}
			if _, has := block[k]; !has {
				settings[k] = v
			}
		}
		panelKey := "panel_remote"
		if ct == "local" {
			panelKey = "panel_local"
		}
		if v, ok := shared[panelKey]; ok {
			if _, has := block["panel"]; !has {
				settings["panel"] = v
			}
		}
		_ = decodeWeak(settings, conf.Appearance.Ptr(ct))
	}

	palette, _ := raw["ansi_palette"].(map[string]any)
	for _, ct := range ConnTypes {
		src, ok := palette[ct].(map[string]any)
		if !ok {
			continue
		}
		if block, ok := appearance[ct].(map[string]any); ok {
			if _, has := block["ansi_palette"]; has {
				continue
			}
		}
		_ = decodeWeak(src, &conf.Appearance.Ptr(ct).AnsiColors)
	}
}

// migrateAnsiPaletteMenuNesting gives each element of a connection type the palette
// of an [ansi_palette.<type>] table that has the colors in itself instead of in a
// "menu", "programbox" and "cli" table. An element that apply_to_cli or
// apply_to_programbox turned off gets none. Files with the element tables have
// nothing at that level, so they are left alone.
func migrateAnsiPaletteMenuNesting(raw map[string]any, conf *AppConfig) {
	palette, _ := raw["ansi_palette"].(map[string]any)
	var apply struct {
		CLI        *bool `toml:"apply_to_cli"`
		ProgramBox *bool `toml:"apply_to_programbox"`
	}
	_ = decodeWeak(palette, &apply)
	for _, ct := range ConnTypes {
		table, _ := palette[ct].(map[string]any)
		var flat AnsiElementColors
		if decodeWeak(table, &flat) != nil || flat == (AnsiElementColors{}) {
			continue
		}
		c := &conf.Appearance.Ptr(ct).AnsiColors
		*c = AnsiColors{AnsiElementColors: flat, ProgramBox: flat, CLI: flat}
		if apply.ProgramBox != nil && !*apply.ProgramBox {
			c.ProgramBox = AnsiElementColors{}
		}
		// Only "local" ever has command line output.
		if ct == "local" && apply.CLI != nil && !*apply.CLI {
			c.CLI = AnsiElementColors{}
		}
	}
}

// migrateAnsiPaletteInheritGap gives "programbox" and "cli" the palette of "menu"
// where an [ansi_palette.<type>] table has a "menu" table but none of theirs:
// v2.20260924.1 wrote it that way for elements that look like the menus.
func migrateAnsiPaletteInheritGap(raw map[string]any, conf *AppConfig) {
	palette, _ := raw["ansi_palette"].(map[string]any)
	for _, ct := range ConnTypes {
		table, _ := palette[ct].(map[string]any)
		if _, has := table["menu"]; !has {
			continue
		}
		c := &conf.Appearance.Ptr(ct).AnsiColors
		if _, has := table["programbox"]; !has {
			c.ProgramBox = c.AnsiElementColors
		}
		if _, has := table["cli"]; !has {
			c.CLI = c.AnsiElementColors
		}
	}
}

// migrateTintRefs rewrites every element's tint reference in its canonical form
// (see TintRefMigrationHook), e.g. a repo scheme saved without its system,
// "repo:dracula", as the one it loads, "repo:base24-dracula".
func migrateTintRefs(conf *AppConfig) {
	if TintRefMigrationHook == nil {
		return
	}
	for _, ct := range ConnTypes {
		c := &conf.Appearance.Ptr(ct).AnsiColors
		for _, element := range []string{"menu", "programbox", "cli"} {
			if e := c.ElementPtr(element); e.Tint != "" {
				e.Tint = TintRefMigrationHook(e.Tint)
			}
		}
	}
}
