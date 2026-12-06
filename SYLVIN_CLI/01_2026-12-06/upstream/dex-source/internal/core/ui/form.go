package ui

import (
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// NewForm mantém as perguntas visuais consistentes entre namespaces.
func NewForm(groups ...*huh.Group) *huh.Form {
	return huh.NewForm(groups...).WithTheme(huh.ThemeFunc(formTheme))
}

// formTheme permite validar a identidade visual dos prompts independentemente
// de TTY, sem mudar a apresentação usada pelos comandos interativos.
func formTheme(dark bool) *huh.Styles {
	styles := huh.ThemeBase(dark)
	accent := lipgloss.Color(DefaultPalette.AccentHex)
	muted := lipgloss.Color(DefaultPalette.MutedHex)
	styles.Focused.Title = styles.Focused.Title.Foreground(accent).Bold(true)
	styles.Focused.SelectedOption = styles.Focused.SelectedOption.Foreground(accent)
	styles.Focused.SelectSelector = styles.Focused.SelectSelector.Foreground(accent)
	styles.Focused.Description = styles.Focused.Description.Foreground(muted)
	styles.Blurred.Description = styles.Blurred.Description.Foreground(muted)

	return styles
}
