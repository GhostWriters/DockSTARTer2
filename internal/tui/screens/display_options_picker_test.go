package screens

import (
	"testing"

	"DockSTARTer2/internal/displayengine"
)

// optionRow returns the Options list's row tagged tag.
func optionRow(t *testing.T, s *DisplayOptionsScreen, tag string) displayengine.MenuItem {
	t.Helper()
	for _, it := range s.optionsMenu.GetItems() {
		if it.Tag == tag {
			return it
		}
	}
	t.Fatalf("no %q row", tag)
	return displayengine.MenuItem{}
}

// checkedTag returns the tag of pc's checked choice.
func checkedTag(pc *displayengine.PickerChoices) string {
	for _, it := range pc.Items {
		if it.Checked {
			return it.Tag
		}
	}
	return ""
}

// TestPickerRowChoices checks each picker row offers its dialog's choices,
// the current one checked, and a pick stages that choice.
func TestPickerRowChoices(t *testing.T) {
	for _, tt := range []struct {
		tag string
		get func(s *DisplayOptionsScreen) any
	}{
		{"Radio Brackets", func(s *DisplayOptionsScreen) any { return s.config.Appearance.Ptr(s.editType).RadioBrackets }},
		{"Dialog Title", func(s *DisplayOptionsScreen) any { return s.config.Appearance.Ptr(s.editType).DialogTitleAlign }},
		{"Hyperlinks", func(s *DisplayOptionsScreen) any { return s.config.Appearance.Ptr(s.editType).Hyperlinks }},
		{"Tab Layout", func(s *DisplayOptionsScreen) any { return s.config.Appearance.Ptr(s.editType).TabLayout }},
		{"Shadow Level", func(s *DisplayOptionsScreen) any { return s.config.Appearance.Ptr(s.editType).ShadowLevel }},
		{"Border Color", func(s *DisplayOptionsScreen) any { return s.config.Appearance.Ptr(s.editType).BorderColor }},
		{"Logo", func(s *DisplayOptionsScreen) any { return s.config.Appearance.Ptr(s.editType).Logo }},
		{"Status Bar Size", func(s *DisplayOptionsScreen) any { return s.config.Appearance.Ptr(s.editType).StatusBarSize }},
	} {
		s := newDisplayOptionsScreen(false, "local", false)
		row := optionRow(t, s, tt.tag)
		if !row.SpaceOnly || row.Action == nil || row.Choices == nil {
			t.Errorf("%s: SpaceOnly %v, Action set %v, Choices set %v; want all", tt.tag, row.SpaceOnly, row.Action != nil, row.Choices != nil)
			continue
		}
		pc := row.Choices()
		if checkedTag(pc) == "" {
			t.Errorf("%s: no choice checked", tt.tag)
		}
		// The last unchecked choice, so a pick of the first can't pass.
		pick := -1
		for i, it := range pc.Items {
			if !it.Checked {
				pick = i
			}
		}
		if pick < 0 {
			t.Errorf("%s: every choice checked", tt.tag)
			continue
		}
		before := tt.get(s)
		s.Update(pc.Pick(pick))
		after := tt.get(s)
		if after == before {
			t.Errorf("%s: picking %q left %v unchanged", tt.tag, pc.Items[pick].Tag, after)
		}
		if got := checkedTag(optionRow(t, s, tt.tag).Choices()); got != pc.Items[pick].Tag {
			t.Errorf("%s: %q checked after the pick; want %q", tt.tag, got, pc.Items[pick].Tag)
		}
	}
}

// TestPickerDialogMatchesChoices checks a picker row's dialog lists the same
// choices its context menu does.
func TestPickerDialogMatchesChoices(t *testing.T) {
	s := newDisplayOptionsScreen(false, "local", false)
	row := optionRow(t, s, "Checkbox Brackets")
	show, ok := row.Action().(displayengine.ShowDialogMsg)
	if !ok {
		t.Fatalf("action gave %T; want ShowDialogMsg", row.Action())
	}
	menu, ok := show.Dialog.(*displayengine.MenuModel)
	if !ok {
		t.Fatalf("dialog %T; want a menu", show.Dialog)
	}
	pc := row.Choices()
	got := menu.GetItems()
	if len(got) != len(pc.Items) {
		t.Fatalf("dialog lists %d; context menu %d", len(got), len(pc.Items))
	}
	for i := range got {
		if got[i].Tag != pc.Items[i].Tag || got[i].Checked != pc.Items[i].Checked || !got[i].IsRadioButton {
			t.Errorf("choice %d: dialog %q/%v, context menu %q/%v", i, got[i].Tag, got[i].Checked, pc.Items[i].Tag, pc.Items[i].Checked)
		}
	}
}
