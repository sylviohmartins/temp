# Verificações de qualidade

## Execução

Priorize as tarefas oficiais do projeto. Execute testes localizados durante o desenvolvimento e amplie o escopo conforme os riscos. Utilize os gates de qualidade e integração aplicáveis. Informe verificações não executadas e limitações.

## Cobertura

- Identifique comportamentos relevantes não exercitados.
- Diferencie cobertura de instruções, funções, branches e outras métricas.
- A cobertura nativa de Go mede statements; não a apresente como branch coverage.
- Preserve escopo e denominador das medições.
- Não altere código ou exclua arquivos apenas para melhorar percentuais.
- Cobertura elevada não garante assertividade, segurança ou ausência de regressões.

## Mutação

Utilize mutation testing para avaliar se os testes detectam alterações artificiais relevantes no comportamento de produção.

1. Confirme que os testes de referência passam.
2. Selecione o escopo conforme a alteração e o custo de execução.
3. Examine mutações sobreviventes e comportamentos afetados.
4. Investigue expectativas ausentes, cenários insuficientes ou mutações equivalentes.
5. Aprimore testes quando houver uma garantia real a verificar.
6. Reexecute a análise pertinente e registre os resultados.

- Diferencie mutantes detectados, sobreviventes, não cobertos, inválidos e inconclusivos conforme a ferramenta.
- Investigue timeouts e limitações do ambiente antes de concluir que uma mutação foi detectada.
- Preserve a definição e o denominador das métricas adotadas.
- Não introduza alterações artificiais em produção apenas para eliminar mutantes.
- Não oculte mutantes ou resultados inconclusivos para melhorar indicadores.
- Controle tempo, paralelismo, memória, espaço em disco e temporários.
- Prefira análises incrementais quando adequadas, sem confundi-las com resultados do módulo inteiro.

## Verificações complementares

| Técnica | Finalidade |
| --- | --- |
| go vet | Identificar problemas analisáveis estaticamente. |
| go test -race | Detectar corridas observadas durante a execução. |
| Fuzzing | Explorar entradas e invariantes. |
| Benchmarks | Medir desempenho em condições comparáveis. |

Utilize fuzzing com sementes representativas e limites de execução. Preserve casos que reproduzam falhas. A ausência de alertas do race detector não comprova inexistência de condições de corrida.

## Referências

- [Go Fuzzing](https://go.dev/doc/security/fuzz/)
- [Data Race Detector](https://go.dev/doc/articles/race_detector)
- [Gremlins](https://gremlins.dev/)
