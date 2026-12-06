package ui

import (
	"reflect"
	"testing"

	"charm.land/huh/v2"
)

func TestFormsUseDexThemeInLightAndDarkModes(t *testing.T) {
	// Subteste: "claro" — Aplica paleta Dex ao formulário no modo claro
	// Subteste: "escuro" — Aplica paleta Dex ao formulário no modo escuro
	for _, dark := range []bool{false, true} {
		name := "claro"
		if dark {
			name = "escuro"
		}

		t.Run(name, func(t *testing.T) {
			styles := formTheme(dark)

			base := huh.ThemeBase(dark)
			if styles == nil || base == nil {
				t.Fatal("o tema do formulário deve estar disponível em ambos os modos")
			}

			if reflect.DeepEqual(styles.Focused.Title, base.Focused.Title) ||
				reflect.DeepEqual(styles.Focused.SelectedOption, base.Focused.SelectedOption) ||
				reflect.DeepEqual(styles.Focused.SelectSelector, base.Focused.SelectSelector) {
				t.Fatal("título e opções selecionadas devem receber a cor de destaque do Dex")
			}

			if reflect.DeepEqual(styles.Focused.Description, base.Focused.Description) ||
				reflect.DeepEqual(styles.Blurred.Description, base.Blurred.Description) {
				t.Fatal("descrições devem receber a paleta secundária do Dex")
			}
		})
	}
}

func TestFormConstructorCreatesGroupWithoutTTY(t *testing.T) {
	// Cenário: Constrói formulário sem exigir terminal interativo
	group := huh.NewGroup(huh.NewInput().Title("Projeto").Value(new(string)))

	form := NewForm(group)
	if form == nil {
		t.Fatal("a construção do formulário interativo deve funcionar sem sessão de terminal")
	}
}
