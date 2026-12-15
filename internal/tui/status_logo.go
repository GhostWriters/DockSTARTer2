package tui

import (
	"bytes"
	"image"
	"image/png"
	"sync"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/displayengine/classic"
	"DockSTARTer2/internal/logger"
)

// statusLogo is the DockSTARTer2 wordmark shown in the status bar in place
// of the application name, decoded once for every session.
var statusLogo = sync.OnceValues(func() (image.Image, error) {
	data, err := assets.GetImage("ds2-wordmark.png")
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
})

// statusIcon is the round DS2 icon shown in the status bar in place of the
// settings icon's text, decoded once for every session.
var statusIcon = sync.OnceValues(func() (image.Image, error) {
	data, err := assets.GetImage("ds2-icon.png")
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
})

// applyImageSupport shows the wordmark in the status bar when the terminal
// draws real pictures. Half-blocks give a one-row picture two pixels of
// height, so the name stays text there.
func (m *AppModel) applyImageSupport(msg tea.ImageSupportMsg) {
	if m.backdrop == nil || m.backdrop.Header == nil {
		return
	}
	img, err := statusLogo()
	if err != nil {
		logger.Warn(m.ctx, "Status bar logo unavailable: %v", err)
		img = nil
	}
	var art *classic.LogoArt
	cols := 0
	if img != nil && msg.Protocol != tea.ImageProtocolHalfBlocks {
		art = classic.NewLogoArt(img, msg.CellWidth, msg.CellHeight)
		cols, _ = msg.ImageSize(art.Image(), 0, 1)
	}
	logger.Debug(m.ctx, "Image support: %s, cell %dx%d px, status bar logo %d cells", msg.Protocol, msg.CellWidth, msg.CellHeight, cols)
	m.backdrop.Header.SetLogo(art, cols)
	// Taller sizes, for the rows a bigger status bar leaves the title.
	var src image.Image
	if art != nil {
		src = img
	}
	m.backdrop.Header.SetLogoSource(src, msg.CellWidth, msg.CellHeight)

	// The icon one row tall, and two or three where the bar gives it them.
	var iconArt, tallArt, largeArt *classic.LogoArt
	if icon, err := statusIcon(); err != nil {
		logger.Warn(m.ctx, "Status bar icon unavailable: %v", err)
	} else if msg.Protocol != tea.ImageProtocolHalfBlocks {
		iconArt = classic.NewIconArt(icon, msg.CellWidth, msg.CellHeight, classic.SettingsIconWidth)
		tallArt = classic.NewTallIconArt(icon, msg.CellWidth, msg.CellHeight, classic.TallIconWidth, classic.TallIconRows)
		largeArt = classic.NewTallIconArt(icon, msg.CellWidth, msg.CellHeight, classic.LargeIconWidth, classic.LargeIconRows)
	}
	m.backdrop.Header.SetIcon(iconArt)
	m.backdrop.Header.SetTallIcon(tallArt)
	m.backdrop.Header.SetLargeIcon(largeArt)
	m.backdrop.InvalidateBackdropCache()
}

// applyTerminalBackground passes the terminal's own background to the status
// bar logo, which outlines or recolours itself to stand out from it.
func (m *AppModel) applyTerminalBackground(msg tea.BackgroundColorMsg) {
	if m.backdrop == nil || m.backdrop.Header == nil {
		return
	}
	m.backdrop.Header.SetTerminalBackground(msg.Color)
}
