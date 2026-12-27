package screens

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"DockSTARTer2/internal/displayengine"
)

// listGroup is one source's items (e.g. Bundled, User) in a grouped list.
type listGroup struct {
	Label string
	Items []displayengine.MenuItem
}

// letterDividerMinItems is how many items a group must show before it gets
// dividers between first letters.
const letterDividerMinItems = 20

// groupedItems joins groups into one list. Each group with items starts
// with a category heading carrying its label, so a filtered list still
// shows where its items come from; in a group with more than
// letterDividerMinItems items, a plain divider also separates each change
// of first letter.
func groupedItems(groups []listGroup) []displayengine.MenuItem {
	var items []displayengine.MenuItem
	for _, g := range groups {
		if len(g.Items) == 0 {
			continue
		}
		items = append(items, displayengine.MenuItem{Tag: g.Label, IsSeparator: true, IsCategory: true})
		lastLetter := ""
		for _, it := range g.Items {
			if len(g.Items) > letterDividerMinItems {
				letter := firstLetter(it.Tag)
				if lastLetter != "" && letter != lastLetter {
					items = append(items, displayengine.MenuItem{IsSeparator: true})
				}
				lastLetter = letter
			}
			items = append(items, it)
		}
	}
	return items
}

// firstLetter returns tag's first letter, uppercased, or "#" when it starts
// with anything else.
func firstLetter(tag string) string {
	plain := strings.TrimSpace(displayengine.GetPlainText(tag))
	r, size := utf8.DecodeRuneInString(plain)
	switch {
	case size == 0:
		return ""
	case unicode.IsLetter(r):
		return string(unicode.ToUpper(r))
	}
	return "#"
}

// rowKey is what a row has under its metadata that tells it from the others in its list:
// the setting it stands for, or an ID.
const rowKey = "key"

// setRows gives menu other rows. The cursor stays on its row, or as near as it gets.
func setRows(menu *displayengine.MenuModel, items []displayengine.MenuItem) {
	cursor := cursorAfter(items, menu.SelectedItem(), menu.Index())
	menu.SetItems(items)
	menu.Select(rowAt(items, cursor))
}

// selectChecked moves the cursor of menu, a list of radio buttons, to the checked one, or
// to the first if that isn't there.
func selectChecked(menu *displayengine.MenuModel) {
	items := menu.GetItems()
	checked := slices.IndexFunc(items, func(item displayengine.MenuItem) bool { return item.Checked && !item.IsSeparator })
	menu.Select(rowAt(items, checked))
}

// rowAt returns the index of the row at i, or of the nearest one if that's a heading.
func rowAt(items []displayengine.MenuItem, i int) int {
	for j := max(i, 0); j < len(items); j++ {
		if !items[j].IsSeparator {
			return j
		}
	}
	for j := min(i, len(items)) - 1; j >= 0; j-- {
		if !items[j].IsSeparator {
			return j
		}
	}
	return 0
}

// cursorAfter returns the index of the row in items that focused, the one at cursor before,
// is now: the one with its setting, else one of the same name, a scheme's other format. For
// a row without a setting it's cursor again.
func cursorAfter(items []displayengine.MenuItem, focused displayengine.MenuItem, cursor int) int {
	setting, ok := focused.Metadata[rowKey]
	if !ok {
		return cursor
	}
	sameName := -1
	for i, item := range items {
		switch value, ok := item.Metadata[rowKey]; {
		case ok && value == setting:
			return i
		case ok && setting != "" && item.Tag == focused.Tag && sameName < 0:
			sameName = i
		}
	}
	if sameName >= 0 {
		return sameName
	}
	return cursor
}
