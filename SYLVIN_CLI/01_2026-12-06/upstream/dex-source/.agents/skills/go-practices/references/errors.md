# Erros, contexto e recursos

## Erros

- Retorne erros para falhas esperadas; reserve panic para situações excepcionais.
- Acrescente contexto útil sem expor segredos. Use `%w` quando expor a causa fizer parte do contrato.
- Preserve `errors.Is` e `errors.As` quando aplicáveis. Combine falhas independentes, inclusive de limpeza, com `errors.Join` quando suportado.
- Diferencie entrada inválida, indisponibilidade, cancelamento e resultados parciais.
- Introduza sentinelas ou tipos de erro quando houver necessidade de tratamento programático.

## Contexto

Receba `context.Context` como primeiro parâmetro quando pertinente e propague até o I/O. Derive deadlines e timeouts, libere funções de cancelamento e não substitua o contexto por Background no meio de uma operação. Evite guardar contexto em structs. Verifique cancelamento nos limites relevantes e assegure a limpeza.

## Recursos

- Defina propriedade e ciclo de vida de arquivos, streams, sessões e transações.
- Use defer quando apropriado, sem descartar erros de fechamento relevantes.
- Limite leitura, escrita e alocação de dados não confiáveis.
- Considere confinamento, symlinks, permissões e publicação exclusiva conforme o contrato.
- Preserve dados válidos e comunique falhas parciais; remova apenas temporários pertencentes à operação.

## Referências

- [Go 1.13 errors](https://go.dev/blog/go1.13-errors)
- [errors](https://pkg.go.dev/errors)
- [context](https://pkg.go.dev/context)
- [io](https://pkg.go.dev/io)
