package contract

import "testing"

func TestNamePatternMatchesCaseInsensitively(t *testing.T) {
	// Cenário: Aplica filtro de nomes sem diferenciar maiúsculas e minúsculas
	empty, err := CompileNamePattern("")
	if err != nil || empty != nil {
		t.Fatalf("filtro ausente não deve criar regex: %v / %v", empty, err)
	}

	regex, err := CompileNamePattern("System(Out|Err)\\.log$")
	if err != nil || !regex.MatchString("SYSTEMERR.LOG") || !regex.MatchString("systemout.log") {
		t.Fatalf("filtro de nome deve preservar case-insensitive: %v / %v", regex, err)
	}

	if regex.MatchString("SystemOut.log.bak") {
		t.Fatal("filtro não pode ignorar âncora nem sufixo")
	}

	if _, err := CompileNamePattern("["); err == nil {
		t.Fatal("regex malformada deve ser recusada por todos os consumidores")
	}
}

func TestSharedCategoriesValidateInputs(t *testing.T) {
	// Cenário: Aceita categorias de logs conhecidas e recusa valores inválidos
	// Subteste: "#00" — Aceita categoria de logs não informada
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"", true},
		// Cenário: Aceita categoria geral de logs
		{"all", true},
		// Cenário: Aceita categoria de logs da aplicação
		{"app", true},
		// Cenário: Aceita categoria de logs da JVM
		{"jvm", true},
		// Cenário: Aceita categoria de diagnóstico FFDC
		{"ffdc", true},
		// Cenário: Aceita categoria de logs do agente de nó
		{"nodeagent", true},
		// Cenário: Recusa categoria desconhecida
		{"database", false},
		// Cenário: Recusa variação não cadastrada em maiúsculas
		{"APP", false},
		// Cenário: Recusa categoria com espaços extras
		{" all ", false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			if got := ValidCategory(tc.value); got != tc.valid {
				t.Fatalf("categoria %q: validação = %t, esperado %t", tc.value, got, tc.valid)
			}
		})
	}
}

func TestSharedDepthLimitsValidateInputs(t *testing.T) {
	// Cenário: Valida limites de profundidade compartilhados
	for _, tc := range []struct {
		depth int
		valid bool
	}{
		{-1, false},
		{0, true},
		{1, true},
		{2, true},
		{3, true},
		{4, false},
	} {
		if got := ValidDepth(tc.depth); got != tc.valid {
			t.Errorf("profundidade %d: validação = %t, esperado %t", tc.depth, got, tc.valid)
		}
	}
}
