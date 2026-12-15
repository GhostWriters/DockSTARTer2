package screens

import (
	"strings"

	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// TwoColumnRow is one pre-built display row for a two-column list.
// Build these with RenderTwoColumnRow, then pass the slice to RenderListInBorderedBox.
type TwoColumnRow = string

// TwoColumnRowOpts are a RenderTwoColumnRow row's optional parts.
type TwoColumnRowOpts struct {
	// Lead is drawn before the label (e.g. a checkbox); its width comes
	// out of maxItemW.
	Lead string
	// Disabled draws the label and value in their disabled styles.
	Disabled bool
	// Bracketed puts the menu brackets, when on, around the lead and label:
	// the opening one in the last blank column before the lead, the closing
	// one in the column after the label.
	Bracketed bool
}

// listRowStyle returns a menu list's style for tag (e.g. "Tag", "TagKey",
// "Item"): its Focused variant on the focused row, its disabled form (see
// displayengine.ResolveDisabledStyle) on a disabled one, on the dialog's
// background unless focused.
func listRowStyle(tag string, focused, disabled bool) lipgloss.Style {
	if focused {
		tag += "Focused"
	}
	var st lipgloss.Style
	if disabled {
		st, _ = displayengine.ResolveDisabledStyle(tag)
	} else {
		st = theme.ThemeSemanticStyle("{{|" + tag + "|}}")
	}
	if !focused {
		st = st.Background(displayengine.GetStyles().Dialog.GetBackground())
	}
	return st
}

// RenderTwoColumnRow builds one row of a dialog list in the menu lists'
// styles: three blank columns (lining it up with an input box's text), a
// label column (Tag, with TagKey on the first character), and an optional
// value column (Item). The focused row uses the Focused styles; menu lists
// show no cursor mark.
// maxLabelW is the pre-computed max width of all label strings (for alignment).
// maxItemW is the total usable content width (excluding the three columns).
func RenderTwoColumnRow(label, value string, focused bool, maxLabelW, maxItemW int, opts TwoColumnRowOpts) string {
	neutralStyle := lipgloss.NewStyle().Background(displayengine.GetStyles().Dialog.GetBackground())
	valStyle := listRowStyle("Item", focused, opts.Disabled)
	keyStyle := listRowStyle("TagKey", focused, opts.Disabled)
	tagStyle := listRowStyle("Tag", focused, opts.Disabled)
	renderLabel := func(label string) string {
		r := []rune(label)
		if len(r) == 0 {
			return ""
		}
		return keyStyle.Render(string(r[0])) + tagStyle.Render(string(r[1:]))
	}
	maxItemW = max(maxItemW-lipgloss.Width(opts.Lead), 0)
	maxLabelW = min(maxLabelW, maxItemW)

	open, closeCh := displayengine.RenderBoxBrackets(opts.Bracketed, neutralStyle)
	cursorRendered := neutralStyle.Render(strutil.Repeat(" ", max(0, 3-lipgloss.Width(open)))) + open + opts.Lead
	// closeAfter returns n blank columns after a label, the first holding
	// the closing bracket.
	closeAfter := func(n int) string {
		if n < lipgloss.Width(closeCh) {
			return neutralStyle.Render(strutil.Repeat(" ", n))
		}
		return closeCh + neutralStyle.Render(strutil.Repeat(" ", n-lipgloss.Width(closeCh)))
	}

	if value == "" {
		// Label-only row (no value, e.g. the All row): use the full item
		// width, not maxLabelW, which only reflects the label column.
		if lipgloss.Width(label) > maxItemW {
			label = displayengine.TruncateRight(label, maxItemW)
		}
		labelW := lipgloss.Width(label)
		labelStr := renderLabel(label)
		trailW := maxItemW + 1 - 2 - labelW
		if trailW < 0 {
			trailW = 0
		}
		return cursorRendered + labelStr + closeAfter(trailW)
	}

	// Two-column row.
	if lipgloss.Width(label) > maxLabelW {
		label = displayengine.TruncateRight(label, maxLabelW)
	}
	labelW := lipgloss.Width(label)
	labelStr := renderLabel(label)
	pad := maxLabelW - labelW
	paddingStr := closeAfter(pad + 2) // align + 2-space gap

	valW := lipgloss.Width(value)
	remaining := maxItemW - maxLabelW - 2
	if remaining < 0 {
		remaining = 0
	}
	if valW > remaining {
		value = displayengine.TruncateRight(value, remaining)
		valW = remaining
	}
	trailW := maxItemW + 1 - 2 - maxLabelW - 2 - valW
	if trailW < 0 {
		trailW = 0
	}
	return cursorRendered + labelStr + paddingStr + valStyle.Render(console.Literal(value)) + neutralStyle.Render(strutil.Repeat(" ", trailW))
}

// RenderListInBorderedBox wraps pre-built list rows in a scrollbar column and a
// titled bordered box, replacing the bottom border with a scroll-percent indicator
// when the list overflows.
//
//   - title:      section title rendered in the box's top border
//   - listLines:  already-rendered rows (one per list item, not yet joined)
//   - totalRows:  total logical rows in the full (un-windowed) list
//   - visRows:    visible row budget (m.maxVis equivalent)
//   - offsetRows: first logical row currently visible (for scroll percent)
//   - sInnerW:    inner width of the section (contentW - 2)
//   - targetH:    total height of the bordered box including top/bottom borders
//   - focused:    whether the list has keyboard focus
//   - ctx:        style context
func RenderListInBorderedBox(
	title string,
	listLines []string,
	totalRows, visRows, offsetRows int,
	sInnerW, targetH int,
	focused bool,
	ctx displayengine.StyleContext,
) (string, displayengine.ScrollbarInfo) {
	// Scrollbar geometry uses the actual physical inner height (targetH - 2);
	// the scrollbar is drawn on the box's right border.
	innerH := targetH - 2
	if innerH < 1 {
		innerH = 1
	}
	listContent := strings.Join(listLines, "\n")

	titleTag := "TitleSubMenu"
	if focused {
		titleTag = "TitleSubMenuFocused"
	}

	section := strings.TrimRight(displayengine.RenderBorderedBoxCtx(
		title, listContent, sInnerW, targetH, focused, true, true,
		ctx.SubmenuTitleAlign, titleTag, ctx,
	), "\n")
	var sb displayengine.Scrollbar
	section = displayengine.ScrollbarOnBorder(&sb, section, true, true, totalRows, innerH, offsetRows, ctx.LineCharacters, ctx.Dialog.GetBackground())
	sbInfo := sb.Info

	if sbInfo.Needed {
		scrollPct := 0.0
		if totalRows > visRows {
			scrollPct = float64(offsetRows) / float64(totalRows-visRows)
			if scrollPct > 1.0 {
				scrollPct = 1.0
			}
		}
		lines := strings.Split(section, "\n")
		if len(lines) > 0 {
			lines[len(lines)-1] = displayengine.BuildScrollPercentBottomBorder(sInnerW+2, scrollPct, focused, ctx)
			section = strings.Join(lines, "\n")
		}
	}

	return section, sbInfo
}

// ListBoxHitRegions returns the hit regions used by scrollable list boxes.
//
//  1. Outer box region (boxID) at z=baseZ — covers entire bordered box including
//     borders; clicking here focuses the list without selecting an item.
//
//  2. Inner content region (contentID) at z=baseZ+5 — covers only the content
//     rows excluding the scrollbar; clicking here focuses AND selects the item.
//
// boxX, boxY: top-left of the bordered box (at the top-left border character).
// boxW: total width of the box including borders (sInnerW + 2).
// contentH: visible content row count (m.maxVis).
func ListBoxHitRegions(
	boxID, contentID string,
	boxX, boxY, boxW, contentH int,
	baseZ int,
	label string,
	info displayengine.ScrollbarInfo,
	help *displayengine.HelpContext,
) []displayengine.HitRegion {
	var regions []displayengine.HitRegion

	// Outer box: covers borders and content. Total height = contentH + 2.
	box := displayengine.HitRegion{
		ID:     boxID,
		X:      boxX,
		Y:      boxY,
		Width:  boxW,
		Height: contentH + 2,
		ZOrder: baseZ,
		Label:  label,
	}
	if help != nil {
		box.Help = help
	}
	regions = append(regions, box)
	if contentH <= 0 {
		return regions
	}

	// Inner content rows (between the borders; the scrollbar is on the right one).
	regions = append(regions, displayengine.HitRegion{
		ID:     contentID,
		X:      boxX + 1,
		Y:      boxY + 1,
		Width:  boxW - 2, // excludes the borders
		Height: contentH,
		ZOrder: baseZ + 5,
		Label:  label,
		Help:   help,
	})

	// Scrollbar hits (detailed targets for up/down/track/thumb)
	if info.Needed && displayengine.IsScrollbarEnabled() {
		sbX := boxX + boxW - 1 // the right border
		regions = append(regions, displayengine.ScrollbarHitRegions(boxID, sbX, boxY+1, info, baseZ, label)...)
	} else {
		// Generic fallback if no scrollbar is drawn (not needed, off, or not yet computed)
		regions = append(regions, displayengine.HitRegion{
			ID:     boxID,
			X:      boxX + boxW - 1,
			Y:      boxY + 1,
			Width:  1,
			Height: contentH,
			ZOrder: baseZ + 8,
			Label:  label,
		})
	}

	return regions
}
