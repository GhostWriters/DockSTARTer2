package classic

// GetAvailableDialogSize returns the maximum size for dialog content
// accounting for header, separator, helpline, shadow, and log panel.
func GetAvailableDialogSize(width, height int, hasHalo bool) (int, int) {
	if width == 0 || height == 0 {
		return 0, 0
	}

	// Use Layout helpers for consistent calculations
	layout := GetLayout()
	hasShadow := ActiveAppearance().Shadow

	// Calculate header height dynamically for sizing
	header := NewHeaderModel()
	header.SetWidth(width - 2)
	headerH := header.Height()

	availableWidth, availableHeight := layout.ContentArea(width, height, hasShadow, hasHalo, headerH, layout.HelplineHeight)

	availableHeight = max(availableHeight, 5)

	return availableWidth, availableHeight
}
