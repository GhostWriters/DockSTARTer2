package glyphs

const (
	// RadioOn (•) - Bullet (U+2022) in parens
	RadioOn = "(•)"
	// RadioOff - empty parens
	RadioOff = "( )"

	// CheckOn (✓) - Check Mark (U+2713) in brackets
	CheckOn = "[✓]"
	// CheckOff - empty brackets
	CheckOff = "[ ]"

	// CheckOnBare/CheckOffBare are the same width as CheckOn/CheckOff but with
	// the brackets replaced by blank space -- used for regular (non-flow)
	// checkbox lists so the brackets appear only when that row has keyboard
	// focus, matching App Selection's [AppName]-style focus indicator.
	CheckOnBare  = " ✓ "
	CheckOffBare = "   "

	// CheckSome/CheckSomeBare mark a checkbox standing for several others
	// when only some of them are checked (e.g. a list's "All" row). The
	// same in line and ASCII modes.
	CheckSome     = "[-]"
	CheckSomeBare = " - "

	// RadioOnBare/RadioOffBare are the same idea as CheckOnBare/CheckOffBare
	// but for radio buttons -- the bullet still shows on the checked item
	// regardless of cursor position, but the parens themselves only appear on
	// whichever row currently has keyboard focus (they "travel" with the
	// cursor rather than staying pinned to the checked item).
	RadioOnBare  = " • "
	RadioOffBare = "   "

	// SubMenuExpanded (▾) - Black Down-Pointing Small Triangle (U+25BE), matching
	// the small-triangle family used by the title focus indicators (▸/◂) rather
	// than the larger ▼/▶ triangles, which render as colored emoji in some fonts.
	SubMenuExpanded      = "▾"
	SubMenuExpandedAscii = "v"

	// SubMenuCollapsed (▸) - Black Right-Pointing Small Triangle (U+25B8), same
	// glyph already used elsewhere for focus indicators (dialog_border_box.go,
	// dialog_render.go, menu_borders.go).
	SubMenuCollapsed      = "▸"
	SubMenuCollapsedAscii = ">"

	// ASCII variants
	RadioOnAscii      = "(*)"
	RadioOffAscii     = "( )"
	CheckOnAscii      = "[x]"
	CheckOffAscii     = "[ ]"
	CheckOnBareAscii  = " x "
	CheckOffBareAscii = "   "
	RadioOnBareAscii  = " * "
	RadioOffBareAscii = "   "

	// InvalidMarker (▲) - Black Up-Pointing Triangle (U+25B2)
	InvalidMarker      = "▲"
	InvalidMarkerAscii = "!"

	// LockedMarker (×) - Multiplication Sign (U+00D7)
	LockedMarker      = "×"
	LockedMarkerAscii = "!"

	// Status bar update markers
	UpdateAvailable      = "•" // U+2022 Bullet — update is available
	UpdateAvailableAscii = "*"
	UpdateApplied        = "✓" // U+2713 Check Mark — update was applied, restart pending
	UpdateAppliedAscii   = "!"
	UpdateError          = "▲" // U+25B2 Black Up-Pointing Triangle — update check error
	UpdateErrorAscii     = "?"

	// Title bar widgets
	HelpWidget         = "?"
	CloseWidget        = "×" // Multiplication Sign (U+00D7)
	CloseWidgetAscii   = "X"
	RefreshWidget      = "↺" // Anticlockwise Open Circle Arrow (U+21BA)
	RefreshWidgetAscii = "R"

	// Status bar settings icon, shown in brackets left of the hostname.
	// Not ⚙ or ☰: many fonts draw them two columns wide.
	SettingsWidget      = "≡" // Identical To (U+2261), a menu icon
	SettingsWidgetAscii = "*"

	// Panel resize widgets
	ResizeUpWidget      = "▲" // Black Up-Pointing Triangle (U+25B2)
	ResizeUpWidgetAscii = "^"
	ResizeDnWidget      = "▼" // Black Down-Pointing Triangle (U+25BC)
	ResizeDnWidgetAscii = "v"

	// Tabbed editor layout widgets. SideBySide uses vertical stripes (▥, a
	// vertical dividing line between columns); Stacked uses horizontal
	// stripes (▤, a horizontal dividing line between rows) -- matching each
	// glyph's visual line direction to the split it represents.
	MaximizeWidget        = "□" // White Square (U+25A1)
	MaximizeWidgetAscii   = "+"
	SideBySideWidget      = "▥" // Square With Vertical Fill (U+25A5)
	SideBySideWidgetAscii = "|"
	StackedWidget         = "▤" // Square With Horizontal Fill (U+25A4)
	StackedWidgetAscii    = "-"

	// TagBracket - focused-row bracket indicator (App Select, Menu Brackets, rename)
	TagBracketOpen       = "❮"
	TagBracketClose      = "❯"
	TagBracketOpenAscii  = "["
	TagBracketCloseAscii = "]"

	// ButtonBracket - small/flat button brackets
	ButtonBracketOpen       = "«"
	ButtonBracketClose      = "»"
	ButtonBracketOpenAscii  = "<"
	ButtonBracketCloseAscii = ">"
)
