---
name: go-testing
description: Orienta a criação, evolução e revisão de testes Go, incluindo testes unitários, integração, table-driven tests, subtestes, BDD, isolamento, cobertura, mutação, concorrência, fuzzing e relatórios. Use ao implementar testes, investigar regressões ou avaliar a qualidade e a eficácia de suítes Go.
---

# Go Testing

Projete testes que demonstrem comportamentos observáveis, preservem contratos e detectem regressões relevantes. Utilize métricas como evidências complementares, não como substitutas da qualidade dos cenários.

## Princípios

- Verifique comportamentos e efeitos, não apenas detalhes de implementação.
- Prefira testes determinísticos, independentes e proporcionais ao risco.
- Utilize mecanismos nativos de Go e ferramentas adotadas pelo projeto.
- Preserve a integridade dos testes, fixtures e resultados existentes.

## Procedimento

1. Identifique contratos, comportamentos e riscos afetados.
2. Consulte os testes existentes e as convenções do projeto.
3. Escolha o nível de teste e carregue as referências pertinentes.
4. Implemente cenários com entradas, efeitos e expectativas verificáveis.
5. Execute os testes relevantes e verificações complementares aplicáveis.
6. Informe resultados, falhas, métricas observadas e limitações.

## Referências

| Assunto | Referência |
| --- | --- |
| Estratégia e níveis de teste | [strategy.md](references/strategy.md) |
| Cenários, organização e asserções | [scenarios.md](references/scenarios.md) |
| BDD e rastreabilidade | [bdd.md](references/bdd.md) |
| Isolamento, fakes e fixtures | [isolation.md](references/isolation.md) |
| Cobertura, mutação e verificações | [verification.md](references/verification.md) |
| Relatórios e evidências | [reporting.md](references/reporting.md) |

## Critérios de conclusão

- Cenários relevantes, reproduzíveis e com expectativas explícitas.
- Falhas diagnosticáveis e asserções capazes de detectar regressões.
- Dependências externas controladas e recursos liberados.
- Contratos e garantias de segurança preservados.
- Verificações executadas conforme o escopo, com limitações explícitas.
