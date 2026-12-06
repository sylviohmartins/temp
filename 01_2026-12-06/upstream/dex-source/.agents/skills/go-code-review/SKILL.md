---
name: go-code-review
description: Orienta revisões e auditorias de código Go com foco em correção funcional, segurança, arquitetura, compatibilidade, concorrência, desempenho e testes. Use ao revisar alterações, diffs, pull requests, merge requests ou implementações existentes para identificar defeitos, regressões e riscos verificáveis.
---

# Go Code Review

Realize revisões orientadas a evidências, priorizando correção, segurança, compatibilidade e manutenção. Diferencie defeitos de preferências de implementação.

## Procedimento

1. Delimite escopo, finalidade da alteração e contratos afetados.
2. Examine o diff, quando disponível, e o contexto necessário para compreender seus efeitos.
3. Consulte as convenções do projeto e as referências pertinentes.
4. Investigue defeitos, regressões, riscos e lacunas de verificação.
5. Fundamente cada achado com localização, condição e consequência verificável.
6. Priorize os achados e proponha correções proporcionais.
7. Informe verificações executadas, limitações e riscos residuais.

## Referências

| Assunto | Referência |
| --- | --- |
| Correção, arquitetura, compatibilidade e testes | [correctness.md](references/correctness.md) |
| Segurança e fronteiras de confiança | [security.md](references/security.md) |
| Severidade, evidências e comunicação | [findings.md](references/findings.md) |

## Critérios de conclusão

- Achados fundamentados e proporcionais ao impacto.
- Distinção entre defeitos, riscos e oportunidades de melhoria.
- Regressões diferenciadas de problemas preexistentes.
- Ausência de achados artificiais ou duplicados.
- Verificações e limitações explicitadas.
- Código preservado quando a solicitação estiver restrita à revisão.

Quando não houver achados sustentados, informe isso sem declarar ausência absoluta de defeitos.
