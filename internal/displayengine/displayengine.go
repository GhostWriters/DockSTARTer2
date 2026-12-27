// Package displayengine re-exports the public API of the active low-level
// rendering engine (currently internal/displayengine/classic) so call sites
// in internal/tui can depend on a stable import path independent of which
// concrete engine implementation is in use.
package displayengine

import (
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine/classic"
)

// SetConfirmExitFallback overrides classic's Esc/exit-button fallback tea.Cmd.
// A plain `displayengine.ConfirmExitFallback = classic.ConfirmExitFallback`
// var-copy would only ever reassign displayengine's own copy of the func
// value, never the package-level var inside classic that MenuModel.Update
// actually reads -- so this must be a real setter, not a var alias.
func SetConfirmExitFallback(fn func() tea.Cmd) { classic.ConfirmExitFallback = fn }

// SetHeaderUpdateHook overrides classic's header click/wheel reaction hook.
// See SetConfirmExitFallback's doc comment for why this can't be a plain var re-export.
func SetHeaderUpdateHook(fn func(h *HeaderModel, msg tea.Msg) (tea.Model, tea.Cmd)) {
	classic.HeaderUpdateHook = fn
}

// Constants
const (
	HoverButton             = classic.HoverButton
	LinkHitPrefix           = classic.LinkHitPrefix
	LargeTitleBarOverhead   = classic.LargeTitleBarOverhead
	MinDescBesideWidth      = classic.MinDescBesideWidth
	MinDialogHeight         = classic.MinDialogHeight
	ZDialog                 = classic.ZDialog
	DialogTypeInfo          = classic.DialogTypeInfo
	DialogTypeSuccess       = classic.DialogTypeSuccess
	DialogTypeWarning       = classic.DialogTypeWarning
	DialogTypeError         = classic.DialogTypeError
	DialogTypeConfirm       = classic.DialogTypeConfirm
	BorderStyleRounded      = classic.BorderStyleRounded
	DialogShadowHeight      = classic.DialogShadowHeight
	DialogShadowWidth       = classic.DialogShadowWidth
	FocusList               = classic.FocusList
	HeaderFocusNone         = classic.HeaderFocusNone
	HeaderFocusApp          = classic.HeaderFocusApp
	HeaderFocusTmpl         = classic.HeaderFocusTmpl
	HeaderFocusFlags        = classic.HeaderFocusFlags
	HeaderFocusHostname     = classic.HeaderFocusHostname
	HeaderFocusSettings     = classic.HeaderFocusSettings
	HeaderFocusTitle        = classic.HeaderFocusTitle
	IDConsoleInput          = classic.IDConsoleInput
	IDAppVersion            = classic.IDAppVersion
	IDTmplVersion           = classic.IDTmplVersion
	IDPanel                 = classic.IDPanel
	IDPanelToggle           = classic.IDPanelToggle
	IDPanelResize           = classic.IDPanelResize
	IDPanelViewport         = classic.IDPanelViewport
	IDStatusBar             = classic.IDStatusBar
	IDThemePanel            = classic.IDThemePanel
	IDOptionsPanel          = classic.IDOptionsPanel
	IDOverridePanel         = classic.IDOverridePanel
	IDTintPanel             = classic.IDTintPanel
	IDButtonPanel           = classic.IDButtonPanel
	IDListPanel             = classic.IDListPanel
	IDApplyButton           = classic.IDApplyButton
	IDResetButton           = classic.IDResetButton
	IDBackButton            = classic.IDBackButton
	IDExitButton            = classic.IDExitButton
	IDHeaderFlags           = classic.IDHeaderFlags
	IDHeaderHostname        = classic.IDHeaderHostname
	IDHeaderSettings        = classic.IDHeaderSettings
	IDHeaderTitle           = classic.IDHeaderTitle
	LogoText                = classic.LogoText
	SettingsIconWidth       = classic.SettingsIconWidth
	IDInsOvr                = classic.IDInsOvr
	IDPanelResizeUp         = classic.IDPanelResizeUp
	IDPanelResizeDn         = classic.IDPanelResizeDn
	ZScreen                 = classic.ZScreen
	ZModalBaseOffset        = classic.ZModalBaseOffset
	ZModalStackStep         = classic.ZModalStackStep
	DialogMaximized         = classic.DialogMaximized
	DialogAbsoluteCentered  = classic.DialogAbsoluteCentered
	ResizeZoneID            = classic.ResizeZoneID
	PanelWidgetUp           = classic.PanelWidgetUp
	PanelWidgetDn           = classic.PanelWidgetDn
	FocusBtn                = classic.FocusBtn
	ColAdd                  = classic.ColAdd
	ColEnable               = classic.ColEnable
	ColExpand               = classic.ColExpand
	ColName                 = classic.ColName
	ColAddLabel             = classic.ColAddLabel
	ColEnableLabel          = classic.ColEnableLabel
	IDTitleWidgetClose      = classic.IDTitleWidgetClose
	IDTitleWidgetHelp       = classic.IDTitleWidgetHelp
	IDTitleWidgetRefresh    = classic.IDTitleWidgetRefresh
	IDTitleWidgetMaximize   = classic.IDTitleWidgetMaximize
	IDTitleWidgetSideBySide = classic.IDTitleWidgetSideBySide
	IDTitleWidgetReset      = classic.IDTitleWidgetReset
	IDTitleWidgetStacked    = classic.IDTitleWidgetStacked
	IDSaveButton            = classic.IDSaveButton
	IDRefreshButton         = classic.IDRefreshButton
	DialogButtonHeight      = classic.DialogButtonHeight
)

// Types
type (
	BackdropModel         = classic.BackdropModel
	ButtonDef             = classic.ButtonDef
	ButtonRow             = classic.ButtonRow
	ButtonSpec            = classic.ButtonSpec
	CheckboxColumn        = classic.CheckboxColumn
	CloseDialogMsg        = classic.CloseDialogMsg
	ComfortableMinHeight  = classic.ComfortableMinHeight
	ConfigChangedMsg      = classic.ConfigChangedMsg
	Content               = classic.Content
	ContentRow            = classic.ContentRow
	ContentColumn         = classic.ContentColumn
	ContentWrapper        = classic.ContentWrapper
	SubFocusable          = classic.SubFocusable
	TabStrip              = classic.TabStrip
	TabbedPanes           = classic.TabbedPanes
	HeaderedList          = classic.HeaderedList
	FooterBar             = classic.FooterBar
	TitleControl          = classic.TitleControl
	PaneLayoutMsg         = classic.PaneLayoutMsg
	ContextMenuItem       = classic.ContextMenuItem
	ContextMenuModel      = classic.ContextMenuModel
	DialogLayout          = classic.DialogLayout
	DialogType            = classic.DialogType
	DoMsg                 = classic.DoMsg
	FocusItem             = classic.FocusItem
	HeaderFocus           = classic.HeaderFocus
	Layout                = classic.Layout
	HeaderModel           = classic.HeaderModel
	LogoArt               = classic.LogoArt
	HelpContext           = classic.HelpContext
	HelpContextProvider   = classic.HelpContextProvider
	HitRegion             = classic.HitRegion
	HitRegionProvider     = classic.HitRegionProvider
	RightMarginSuppressor = classic.RightMarginSuppressor
	HitRegions            = classic.HitRegions
	KeyHints              = classic.KeyHints
	KeyRepeatGuard        = classic.KeyRepeatGuard
	KeyTracker            = classic.KeyTracker
	LayerHitMsg           = classic.LayerHitMsg
	LayerWheelMsg         = classic.LayerWheelMsg
	LockStateChangedMsg   = classic.LockStateChangedMsg
	MenuItem              = classic.MenuItem
	MenuModel             = classic.MenuModel
	PanelModel            = classic.PanelModel
	RefreshHeaderMsg      = classic.RefreshHeaderMsg
	ScrollDoneMsg         = classic.ScrollDoneMsg
	Scrollbar             = classic.Scrollbar
	ScrollbarDragState    = classic.ScrollbarDragState
	ScrollbarInfo         = classic.ScrollbarInfo
	ShowDialogMsg         = classic.ShowDialogMsg
	StyleContext          = classic.StyleContext
	StylesKey             = classic.StylesKey
	TitleBarFocus         = classic.TitleBarFocus
	TitleBarFocusable     = classic.TitleBarFocusable
	PaneTitleBarFocusable = classic.PaneTitleBarFocusable
	TitleBarRefreshMsg    = classic.TitleBarRefreshMsg
	TitleBarState         = classic.TitleBarState
	TitleSpinner          = classic.TitleSpinner
	ToggleFocusedMsg      = classic.ToggleFocusedMsg
	TriggerHelpMsg        = classic.TriggerHelpMsg
	WidgetDef             = classic.WidgetDef
	TogglePanelMsg        = classic.TogglePanelMsg
	WidgetClearPressMsg   = classic.WidgetClearPressMsg
	MenuDeferredActionMsg = classic.MenuDeferredActionMsg
	PickChoiceMsg         = classic.PickChoiceMsg
	PickerChoices         = classic.PickerChoices
	PanelLinesMsg         = classic.PanelLinesMsg
	ConsoleOutputMsg      = classic.ConsoleOutputMsg
	ConsoleDoneMsg        = classic.ConsoleDoneMsg
)

// Vars
var (
	WidgetRefresh      = classic.WidgetRefresh
	WidgetHelp         = classic.WidgetHelp
	WidgetClose        = classic.WidgetClose
	Keys               = classic.Keys
	RoundedAsciiBorder = classic.RoundedAsciiBorder
)

// Funcs
var (
	AddShadowCtx                   = classic.AddShadowCtx
	AppendContextMenuTail          = classic.AppendContextMenuTail
	ApplyInnerBorderCtx            = classic.ApplyInnerBorderCtx
	ApplyThickBorderCtx            = classic.ApplyThickBorderCtx
	BuildDualLabelBottomBorderCtx  = classic.BuildDualLabelBottomBorderCtx
	BuildInactiveTitleWidgetsFor   = classic.BuildInactiveTitleWidgetsFor
	LabeledBottomBorderSpan        = classic.LabeledBottomBorderSpan
	BuildPlainBottomBorder         = classic.BuildPlainBottomBorder
	BuildScrollPercentBottomBorder = classic.BuildScrollPercentBottomBorder
	ButtonIDMatches                = classic.ButtonIDMatches
	ButtonRowHeight                = classic.ButtonRowHeight
	RenderCheckboxGlyph            = classic.RenderCheckboxGlyph
	RenderBoxBrackets              = classic.RenderBoxBrackets
	RenderSomeCheckedGlyph         = classic.RenderSomeCheckedGlyph
	ResetIconFor                   = classic.ResetIconFor
	ResetIconPressing              = classic.ResetIconPressing
	RenderChangedMarkers           = classic.RenderChangedMarkers
	ResolveDisabledStyle           = classic.ResolveDisabledStyle
	CenterText                     = classic.CenterText
	KeyHintsFor                    = classic.KeyHintsFor
	CurrentConfig                  = classic.CurrentConfig
	ComputeScrollbarInfo           = classic.ComputeScrollbarInfo
	DecideLargeTitleBar            = classic.DecideLargeTitleBar
	Do                             = classic.Do
	EffectivePanelMode             = classic.EffectivePanelMode
	GetActiveContext               = classic.GetActiveContext
	AppearanceContext              = classic.AppearanceContext
	GetAvailableDialogSize         = classic.GetAvailableDialogSize
	GetButtonHitRegions            = classic.GetButtonHitRegions
	GetLayout                      = classic.GetLayout
	GetMenuItemID                  = classic.GetMenuItemID
	GetPlainText                   = classic.GetPlainText
	GetShadowBoxCtx                = classic.GetShadowBoxCtx
	GetSolidBoxCtx                 = classic.GetSolidBoxCtx
	GetStyles                      = classic.GetStyles
	IsTypedText                    = classic.IsTypedText
	ActiveAppearance               = classic.ActiveAppearance
	ActiveStylesKey                = classic.ActiveStylesKey
	BorderTags                     = classic.BorderTags
	HandleScrollbarLayerHit        = classic.HandleScrollbarLayerHit
	HelpContextWidth               = classic.HelpContextWidth
	InitStyles                     = classic.InitStyles
	InjectBorderFlags              = classic.InjectBorderFlags
	IsScrollbarEnabled             = classic.IsScrollbarEnabled
	IsTitleWidgetID                = classic.IsTitleWidgetID
	MaintainBackground             = classic.MaintainBackground
	NewBackdropModel               = classic.NewBackdropModel
	NewButtonRow                   = classic.NewButtonRow
	NewContentRow                  = classic.NewContentRow
	NewContentColumn               = classic.NewContentColumn
	NewTabbedPanes                 = classic.NewTabbedPanes
	NewFooteredList                = classic.NewFooteredList
	DropdownValueMarkup            = classic.DropdownValueMarkup
	InputValueMarkup               = classic.InputValueMarkup
	FirstHeaderFocus               = classic.FirstHeaderFocus
	NextHeaderFocus                = classic.NextHeaderFocus
	ProjectURL                     = classic.ProjectURL
	ChangedIndicatorChars          = classic.ChangedIndicatorChars
	InputFieldStyle                = classic.InputFieldStyle
	NewContextMenuModel            = classic.NewContextMenuModel
	NewHeaderModel                 = classic.NewHeaderModel
	LogoPicture                    = classic.LogoPicture
	AdvanceContentSpinners         = classic.AdvanceContentSpinners
	NewMenuModel                   = classic.NewMenuModel
	NewNumberSinputSection         = classic.NewNumberSinputSection
	NewPanelModel                  = classic.NewPanelModel
	NewPasswordSinputSection       = classic.NewPasswordSinputSection
	NewPlainTextSection            = classic.NewPlainTextSection
	NewSinputSection               = classic.NewSinputSection
	OutputConsoleStyle             = classic.OutputConsoleStyle
	OverlayCentered                = classic.OverlayCentered
	ParseMenuItemIndex             = classic.ParseMenuItemIndex
	RenderBorderedBoxCtx           = classic.RenderBorderedBoxCtx
	RenderBorderedBoxLineBGCtx     = classic.RenderBorderedBoxLineBGCtx
	RenderTopBorderBoxCtx          = classic.RenderTopBorderBoxCtx
	RenderStatusBar                = classic.RenderStatusBar
	RenderHelpline                 = classic.RenderHelpline
	PanelTitle                     = classic.PanelTitle
	RenderCenteredButtonsCtx       = classic.RenderCenteredButtonsCtx
	RenderCenteredButtonsExplicit  = classic.RenderCenteredButtonsExplicit
	RenderConsoleText              = classic.RenderConsoleText
	RenderConsolePlain             = classic.RenderConsolePlain
	RenderDialog                   = classic.RenderDialog
	RenderThemeText                = classic.RenderThemeText
	RenderThemeTextCtx             = classic.RenderThemeTextCtx
	RenderTitleSegmentCtx          = classic.RenderTitleSegmentCtx
	SettingsDividerChars           = classic.SettingsDividerChars
	SettingsDividerShown           = classic.SettingsDividerShown
	SettingsIconText               = classic.SettingsIconText
	RenderBlockDialog              = classic.RenderBlockDialog
	ScanForHyperlinks              = classic.ScanForHyperlinks
	StripHyperlinks                = classic.StripHyperlinks
	ScrollbarHitRegions            = classic.ScrollbarHitRegions
	ScrollbarOnBorder              = classic.ScrollbarOnBorder
	SemanticRawStyle               = classic.SemanticRawStyle
	SetActiveContentStartY         = classic.SetActiveContentStartY
	SetActiveDialogOffset          = classic.SetActiveDialogOffset
	SetActiveScreenSize            = classic.SetActiveScreenSize
	SetKeyTracker                  = classic.SetKeyTracker
	SinputSectionInit              = classic.SinputSectionInit
	SplitWidth                     = classic.SplitWidth
	TagBracketGlyphs               = classic.TagBracketGlyphs
	TextCursorColor                = classic.TextCursorColor
	TextCursorStyle                = classic.TextCursorStyle
	TextCursorFlashStyle           = classic.TextCursorFlashStyle
	TitleBarWidgetRegions          = classic.TitleBarWidgetRegions
	TitleBarHitRegionsFor          = classic.TitleBarHitRegionsFor
	TitleBarWidgetY                = classic.TitleBarWidgetY
	MaxRawTitleWidth               = classic.MaxRawTitleWidth
	TruncateRight                  = classic.TruncateRight
	WidthOfTitleSegment            = classic.WidthOfTitleSegment
	CellWidth                      = classic.CellWidth
)
