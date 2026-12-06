# Ferramentas, dependências e desempenho

## Ferramentas

- Consulte a versão de Go e as tarefas configuradas no projeto.
- Priorize os comandos oficiais do repositório; utilize gofmt, go vet e go test diretamente quando apropriado.
- Respeite o escopo das alterações e dos comandos que modificam arquivos.
- Não adicione ferramentas que reproduzam capacidades existentes sem justificativa.

### Linters de legibilidade

Quando a convenção de leitura do projeto justificar verificações adicionais, avalie [WSL v5](https://github.com/bombsimon/wsl) para espaçamento entre instruções e [Decorder](https://gitlab.com/bosi/decorder) para a ordem de declarações. Ambos podem ser usados via golangci-lint (`wsl_v5` e `decorder`).

- Para WSL, avalie as regras sobre separação após blocos e proximidade entre atribuição e tratamento de erro; não adote autofix global sem revisão.
- Para Decorder, configure a ordem exigida pelo projeto. Não imponha a fusão de todos os tipos, constantes ou variáveis em um único bloco se essa não for a convenção. A ordem de categorias não garante a precedência de funções exportadas nem a separação dos comentários BDD.
- Homologue versões fixas, compatibilidade com o Go utilizado, achados reais, tempo e comportamento local/CI antes de tornar novas regras bloqueantes. Em código existente, planeje a adoção incremental e trate débitos em entregas próprias; não silencie violações novas para obter aprovação.
- Use revisão explícita para aspectos semânticos que os linters não conseguem verificar.

## Dependências

Prefira a biblioteca padrão quando suficiente. Avalie manutenção, licença, segurança, compatibilidade e custo de novas dependências. Preserve go.mod e go.sum coerentes e evite atualizações não relacionadas. Fundamente alertas de segurança em versões e evidências aplicáveis.

## Desempenho

Identifique gargalos com medições, benchmarks e profiling. Considere alocação, memória, buffers, I/O, chamadas externas e limites. Prefira otimizações verificáveis, sem sacrificar clareza ou garantias de segurança. Compare medições em condições equivalentes.

## Referências

- [Go modules](https://go.dev/ref/mod)
- [Go command](https://pkg.go.dev/cmd/go)
- [pprof](https://pkg.go.dev/net/http/pprof)
- [Go vulnerability management](https://go.dev/security/vuln/)
