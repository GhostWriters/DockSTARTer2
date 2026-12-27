package screens

import (
	"testing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
)

// TestOptionRows checks the options list has a row for every appearance setting but the
// theme, and each picker a choice for every value that its setting takes.
func TestOptionRows(t *testing.T) {
	rows := map[string]optionRow{}
	for _, row := range optionRows {
		rows[row.key] = row
	}
	for _, setting := range config.AppearanceSettings {
		if setting.Key == "theme" {
			continue
		}
		row, ok := rows[setting.Key]
		if !ok {
			t.Errorf("no row for %s", setting.Key)
			continue
		}
		delete(rows, setting.Key)
		if row.choices == nil {
			continue
		}
		choices := row.choices.list(config.Appearance{})
		values := len(setting.Choices)
		if values == 0 {
			values = setting.Max - setting.Min + 1
		}
		if len(choices) != values {
			t.Errorf("%s: %d choices for %d values", setting.Key, len(choices), values)
		}
		for _, choice := range choices {
			var a config.Appearance
			if err := a.Set(setting.Key, choice.value); err != nil {
				t.Errorf("%s: %q can't be set: %v", setting.Key, choice.name, err)
			}
		}
	}
	for key := range rows {
		t.Errorf("a row for %s, which isn't a setting", key)
	}
}

// TestOptionPickers checks a picker row offers the same choices in its dialog as in its
// context menu, the current one checked, and that a pick stages that one.
func TestOptionPickers(t *testing.T) {
	for _, row := range optionRows {
		if row.choices == nil {
			continue
		}
		s := newDisplayOptionsScreen(false, "local", false)
		item := itemTagged(t, s.optionsMenu, row.tag)
		if !item.SpaceOnly || item.Action == nil || item.Choices == nil {
			t.Errorf("%s: SpaceOnly %v, Action set %v, Choices set %v; want all", row.tag, item.SpaceOnly, item.Action != nil, item.Choices != nil)
			continue
		}
		menu := item.Choices()
		if checkedTag(menu.Items) == "" {
			t.Errorf("%s: no choice checked", row.tag)
		}
		dialog := only[displayengine.ShowDialogMsg](t, do(t, s, item.Action)).Dialog.(*displayengine.MenuModel).GetItems()
		if len(dialog) != len(menu.Items) {
			t.Fatalf("%s: %d choices in the dialog, %d in the context menu", row.tag, len(dialog), len(menu.Items))
		}
		pick := -1 // the last one that isn't checked
		for i, it := range menu.Items {
			if dialog[i].Tag != it.Tag || dialog[i].Checked != it.Checked || !dialog[i].IsRadioButton {
				t.Errorf("%s: choice %d is %q/%v in the dialog, %q/%v in the context menu", row.tag, i, dialog[i].Tag, dialog[i].Checked, it.Tag, it.Checked)
			}
			if !it.Checked {
				pick = i
			}
		}
		before := s.tab().Get(row.key)
		send(t, s, menu.Pick(pick))
		if after := s.tab().Get(row.key); after == before {
			t.Errorf("%s: picking %q left %v", row.tag, menu.Items[pick].Tag, after)
		}
		if got := checkedTag(itemTagged(t, s.optionsMenu, row.tag).Choices().Items); got != menu.Items[pick].Tag {
			t.Errorf("%s: %q checked after the pick; want %q", row.tag, got, menu.Items[pick].Tag)
		}
	}
}
