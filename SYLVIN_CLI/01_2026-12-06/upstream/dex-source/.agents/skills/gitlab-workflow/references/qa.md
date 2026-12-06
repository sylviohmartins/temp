# QA — Validação funcional

Comprove os critérios de aceite e comportamentos observáveis da revisão entregue. QA complementa os quality gates de [validation.md](validation.md); não substitui testes técnicos nem a aprovação da MR.

## Casos de teste

- Derive os casos do aceite, diff e riscos. Identifique-os por `TC-<IID>-<NNN>`, com título conciso em português, verbo no infinitivo e comportamento verificável. Preserve IDs em reexecuções; relacione IDs BDD existentes quando pertinente.
- Defina pré-condições específicas, execução (comando copiável ou passos), esperado e evidência necessária. Reutilize condições comuns no resumo. Apresente checklist individual quando a execução depender do responsável.
- Execute preferencialmente na revisão exata da MR antes do merge; confirme a integração no destino quando necessário. Use testes automatizados, PTY e artefatos existentes sempre que demonstrarem o contrato. Execute manualmente apenas os casos que exigirem intervenção ou não possuírem automação adequada.
- Compare esperado e observado. Estados: **Aprovado**, **Reprovado**, **Bloqueado**, **Não executado**, **Não aplicável**. Erro esperado é aprovação quando corresponde ao contrato. Justifique bloqueios e não aplicabilidade. Não aprove resultados não comprovados.
- Registre ambiente, SHA, fase (pré-merge ou pós-merge), execução (manual, automatizada ou híbrida) e contagem por estado. Indique origem por caso somente quando variar. Separe revisões e ambientes distintos; exponha falhas e próximas ações no resumo.

## Evidências

Selecione evidências proporcionais ao comportamento, sem duplicar relatórios ou exigir captura para todos os casos.

| Comportamento | Evidência |
| --- | --- |
| Ajuda, menus, tabelas e progresso | Captura de terminal/PTY ou saída textual. |
| Saída estruturada | Arquivo e validação do contrato. |
| Erro, cancelamento e parcialidade | Saída, estado final e código de retorno quando medido. |
| Configuração, inventário e credenciais | Fixtures sanitizadas, estado e ausência de efeitos indevidos. |
| Logs, transferências e arquivos | Amostra, tamanho, checksum ou comparação. |
| Health, Host, providers e operações remotas | Alvo de teste autorizado, medições e resposta observada. |
| Deploy, rollback e operações com efeitos | Ambiente isolado autorizado e estado antes/depois; dry-run não comprova efeito real. |
| Code, Arch e Docs | Regra, resultado e artefato pertinente. |

Nomeie anexos `tc-<IID>-<NNN>-<descrição>.<ext>` (ASCII, minúsculas). Renderize imagens raster inline; use links descritivos para logs, dados estruturados, documentos, vídeos e demais arquivos. Trechos curtos podem aparecer em bloco de código. Informe retenção de artefatos quando relevante. Revise e sanitize conteúdo, nomes, credenciais e dados privados; não use produção sem autorização.

## Registro

Preencha [assets/qa-report.md](../assets/qa-report.md) com resultados reais, omitindo campos vazios e instruções. Use um bloco recolhível por caso, fechado por padrão. Informe código de saída quando pertinente e efetivamente medido. Mantenha o resumo curto, sem repetir quality gates, descrição da entrega ou relatório completo. Use rótulos inline para pré-condições, esperado e observado quando couberem em texto breve; reserve blocos para comandos, passos e evidências. Não repita a mesma informação em observado e na evidência textual; registre o resultado verificável e referencie a evidência. Use títulos específicos, sem repetir estado no corpo. Não inclua notas sobre ferramentas, preparação de anexos ou sanitização, salvo quando limitarem a interpretação do resultado.

Envie anexos conforme [tooling.md](tooling.md). Registre um comentário por conjunto de casos, fase e revisão conforme [merge-requests.md](merge-requests.md). O mesmo formato vale para execução manual e automatizada. Encaminhe falhas e refinamentos conforme [issues.md](issues.md); não amplie o escopo automaticamente.
