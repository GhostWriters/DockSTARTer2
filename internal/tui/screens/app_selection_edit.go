package screens

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/displayengine"
)

// nameEdit is an instance's name being typed, in a row of its own.
type nameEdit struct {
	base     string // the app that it's an instance of
	niceName string // base's
	text     string // typed so far
	err      string // what's wrong with it
	// renaming is the row that the edited one stands for, nil for a new instance.
	renaming *displayengine.MenuItem
}

// label is the instance's name as typed so far.
func (e *nameEdit) label() string {
	if e.text == "" {
		return e.niceName
	}
	return e.niceName + "__" + appenv.CapitalizeFirstLetter(e.text)
}

// row is the row that the name is typed in.
func (e *nameEdit) row() displayengine.MenuItem {
	ctx := context.Background()
	what := "Type a name for the new instance of " + appenv.StyledDisplayName(ctx, e.base)
	if e.renaming != nil {
		what = "Rename the instance " + appenv.StyledInstanceName(ctx, e.renaming.Metadata["appName"])
	}
	row := displayengine.MenuItem{
		Tag:        e.label(),
		Help:       what + ". Press {{|KeyCap|}}[Enter]{{[-]}} to confirm, {{|KeyCap|}}[Esc]{{[-]}} to cancel.",
		IsEditing:  true,
		IsSubItem:  true,
		IsCheckbox: true,
		Selectable: true,
		Checked:    true,
		BaseApp:    e.base,
	}
	if e.renaming != nil {
		row.Checked = e.renaming.Checked
	}
	if e.err != "" {
		row.Tag += "  {{|TitleError|}}" + e.err + "{{[-]}}"
	}
	return row
}

// editRow returns the row that a name is being typed in.
func (s *AppSelectionScreen) editRow() int {
	return slices.IndexFunc(s.GetItems(), func(it displayengine.MenuItem) bool { return it.IsEditing })
}

// addInstance has a name typed for a new instance of base, which has a group.
func (s *AppSelectionScreen) addInstance(base string) {
	rows := slices.Clone(s.GetItems())
	i := slices.IndexFunc(rows, func(it displayengine.MenuItem) bool { return it.IsAddInstance && it.BaseApp == base })
	if s.edit != nil || i < 0 {
		return
	}
	s.edit = &nameEdit{base: base, niceName: appenv.GetNiceName(context.Background(), base)}
	s.SetItems(slices.Insert(rows, i, s.edit.row()))
	s.Select(i)
}

// canRename reports whether it is an instance that only has a name here so far: one
// in the files has variables by its name.
func canRename(it displayengine.MenuItem) bool {
	return it.IsCheckbox && !it.IsEditing && !it.WasAdded && !it.IsReferenced
}

// rename has the name of row idx typed again. An app without instances gets a group
// for it first.
func (s *AppSelectionScreen) rename(idx int) {
	rows := s.GetItems()
	if s.edit != nil || idx < 0 || idx >= len(rows) || !rows[idx].IsCheckbox {
		return
	}
	row := rows[idx]
	if !row.IsSubItem {
		s.expand(row.BaseApp)
		s.tidy(row.BaseApp)
		idx = s.Index()
		row = s.GetItems()[idx]
	}
	if !canRename(row) {
		return
	}
	s.edit = &nameEdit{
		base:     row.BaseApp,
		niceName: appenv.GetNiceName(context.Background(), row.BaseApp),
		text:     appenv.AppNameToInstanceName(row.Metadata["appName"]),
		renaming: &row,
	}
	s.SetItem(idx, s.edit.row())
	s.Select(idx)
	// The name comes after Enable, which Esc goes back to.
	s.SetActiveColumn(displayengine.ColEnable)
}

// editKey does what a key does while a name is typed.
func (s *AppSelectionScreen) editKey(msg tea.KeyPressMsg) {
	switch msg.String() {
	case "enter":
		s.confirmEdit()
	case "esc":
		s.cancelEdit()
	case "backspace", "ctrl+h": // which some terminals send for it
		if text := []rune(s.edit.text); len(text) > 0 {
			s.setEditText(string(text[:len(text)-1]), "")
		}
	default:
		if msg.Text != "" {
			s.setEditText(s.edit.text+strings.ToUpper(msg.Text), "")
		}
	}
}

// setEditText shows text as the name typed so far, and err as what's wrong with it.
func (s *AppSelectionScreen) setEditText(text, err string) {
	s.edit.text, s.edit.err = text, err
	s.SetItem(s.editRow(), s.edit.row())
}

// cancelEdit ends the typing without a change.
func (s *AppSelectionScreen) cancelEdit() {
	i := s.editRow()
	if old := s.edit.renaming; old != nil {
		s.SetItem(i, *old)
	} else {
		s.SetItems(slices.Delete(slices.Clone(s.GetItems()), i, i+1))
	}
	s.edit = nil
}

// confirmEdit gives the instance the name that was typed, if it can have that.
func (s *AppSelectionScreen) confirmEdit() {
	edit := s.edit
	name := edit.base
	if edit.text != "" {
		name += "__" + edit.text
	}
	if edit.renaming != nil && name == edit.renaming.Metadata["appName"] {
		s.cancelEdit()
		return
	}
	switch {
	case edit.text != "" && !appenv.InstanceNameIsValid(edit.text):
		s.setEditText(edit.text, "reserved name")
		return
	case !appenv.IsAppNameValid(name):
		s.setEditText(edit.text, "invalid name")
		return
	}

	named := func(it displayengine.MenuItem) bool { return it.IsSubItem && it.Metadata["appName"] == name }
	rows := slices.Clone(s.GetItems())
	if i := slices.IndexFunc(rows, named); i >= 0 {
		if rows[i].Checked || rows[i].WasAdded {
			s.setEditText(edit.text, "already exists")
			return
		}
		// It's there without being added: it's added now, or takes the new name.
		rows = slices.Delete(rows, i, i+1)
	}

	row := instanceRow(context.Background(), s.apps, name)
	row.IsNew, row.Checked, row.Enabled = true, true, true
	if edit.renaming != nil && edit.renaming.Checked {
		row.Enabled = edit.renaming.Enabled
	}
	i := slices.IndexFunc(rows, func(it displayengine.MenuItem) bool { return it.IsEditing })
	rows[i] = row
	if edit.renaming == nil && edit.text != "" {
		// With a named instance the app itself no longer needs a row to be added by,
		// unless the files have it.
		rows = slices.DeleteFunc(rows, func(it displayengine.MenuItem) bool {
			return it.IsSubItem && it.Metadata["appName"] == edit.base && !it.Checked && !it.WasAdded && !it.IsReferenced
		})
	}
	sortInstances(rows, edit.base)
	s.edit = nil
	s.SetItems(rows)

	// A renamed instance stays selected. After adding one, the row to add another
	// is.
	s.Select(slices.IndexFunc(rows, func(it displayengine.MenuItem) bool {
		if edit.renaming != nil {
			return named(it)
		}
		return it.IsAddInstance && it.BaseApp == edit.base
	}))
}

// sortInstances sorts the instances in base's group by name.
func sortInstances(rows []displayengine.MenuItem, base string) {
	inGroup := func(it displayengine.MenuItem) bool { return it.IsSubItem && it.BaseApp == base }
	first := slices.IndexFunc(rows, inGroup)
	if first < 0 {
		return
	}
	last := first
	for last < len(rows) && inGroup(rows[last]) {
		last++
	}
	slices.SortFunc(rows[first:last], func(a, b displayengine.MenuItem) int {
		return strings.Compare(a.Metadata["appName"], b.Metadata["appName"])
	})
}
