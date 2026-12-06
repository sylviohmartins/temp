# Cenários e organização dos testes

## Nomenclatura

- Utilize nomes curtos, claros e orientados ao comportamento.
- Preserve as convenções de idioma do projeto.
- Diferencie condições e expectativas sem descrever detalhes internos desnecessários.
- Mantenha nomes de subtestes semanticamente distintos e estáveis quando utilizados por ferramentas ou relatórios.

Exemplos: `TestRejectsInvalidInput`, `TestPreservesExistingFile` e `TestTransferCanceled`.

## Organização

- Mantenha testes próximos às responsabilidades de produção, conforme a organização do projeto.
- Acrescente cenários aos arquivos existentes quando compartilharem o mesmo contrato.
- Separe arquivos quando plataforma, build tags, integração ou responsabilidades independentes justificarem.
- Escolha testes internos ou externos ao pacote conforme o contrato exercitado.
- Preserve convenções estruturais e de ordenação do repositório.
- Evite criar arquivos apenas em função de ciclos de cobertura.

## Table-driven tests e subtestes

Use tabelas quando os casos compartilharem preparação, operação e estrutura de verificação.

```go
func TestTrimSpace(t *testing.T) {
    cases := []struct {
        name  string
        input string
        want  string
    }{
        {name: "empty", input: "", want: ""},
        {name: "surrounding spaces", input: " go ", want: "go"},
    }

    for _, tc := range cases {
        t.Run(tc.name, func(t *testing.T) {
            if got := strings.TrimSpace(tc.input); got != tc.want {
                t.Fatalf("TrimSpace(%q) = %q; want %q",
                    tc.input, got, tc.want)
            }
        })
    }
}
```

O exemplo utiliza os imports testing e strings. Separe cenários com ciclos de vida ou expectativas substancialmente diferentes.

## Asserções

- Verifique resultados, erros e efeitos relevantes.
- Utilize `errors.Is` e `errors.As` quando a identidade do erro fizer parte do contrato.
- Verifique ausência de efeitos em operações recusadas ou canceladas quando exigido.
- Utilize `t.Fatal` ou `t.Fatalf` quando a continuação depender da condição verificada.
- Utilize mensagens que identifiquem entrada, resultado observado e expectativa.
- Evite reproduzir a lógica de produção nas asserções.
- Utilize snapshots para contratos estáveis, não como substitutos indiscriminados de verificações precisas.

Reorganizar testes não autoriza remover cenários, enfraquecer asserções ou modificar produção incidentalmente.

## Referências oficiais

- [testing](https://pkg.go.dev/testing)
- [Using Subtests and Sub-benchmarks](https://go.dev/blog/subtests)
