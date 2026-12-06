# 03 — Issues e acompanhamento

## Conteúdo

- [Cadastro](#cadastro)
- [Labels](#labels)
- [Board e estados](#board-e-estados)
- [Achados e refinamentos](#achados-e-refinamentos)
- [Definition of Ready](#definition-of-ready)
- [Research e entregas sem código](#research-e-entregas-sem-código)
- [Definition of Done](#definition-of-done)
- [Critérios de conclusão](#critérios-de-conclusão)
- [Continuidade](#continuidade)
- [Fontes oficiais](#fontes-oficiais)

## Cadastro

Obtenha autorização para cadastrar ou alterar o planejamento. Consulte [planning.md](planning.md) quando o plano ainda não estiver definido.

- Consulte issues abertas e fechadas, labels locais e herdadas, milestones e boards. Reutilize recursos equivalentes.
- Aplique [editorial.md](editorial.md) ao redigir títulos, descrições, critérios de aceite e referências.
- Use os templates versionados em `.gitlab/issue_templates/`, conforme o projeto. Quando adotados, Initiative, Feature, Bug e Research cobrem os principais tipos; tasks e maintenance podem reutilizar Feature.
- No Free, use `relates to` quando disponível para vincular entregas à iniciativa e representar dependências confirmadas; registre a direção das dependências na descrição. Não presuma bloqueio automático nem converta referências de implementação ou ordem recomendada em dependências.
- Consulte os vínculos existentes antes de cadastrar novos. Preserve relações adicionais até que sua finalidade seja analisada e uma eventual remoção seja autorizada. Se faltar capacidade de leitura ou escrita, siga [tooling.md](tooling.md).
- Cadastre primeiro os recursos dos quais as issues dependem. Use IIDs reais e, em falhas parciais, retome sem duplicar.

## Labels

Reutilize labels existentes quando equivalentes. Para projetos novos, use o catálogo de referência abaixo conforme a necessidade; derive labels de área dos domínios reais do projeto.

| Nome | Cor | Descrição |
| --- | --- | --- |
| `type::initiative` | `#475569` | Iniciativa composta por múltiplas entregas. |
| `type::feature` | `#2563EB` | Capacidade funcional nova ou ampliada. |
| `type::task` | `#64748B` | Trabalho técnico necessário e verificável. |
| `type::bug` | `#DC2626` | Correção de comportamento incorreto. |
| `type::research` | `#9333EA` | Investigação com resultado ou decisão verificável. |
| `type::maintenance` | `#0F766E` | Manutenção e melhoria de engenharia. |
| `status::ready` | `#0284C7` | Preparada para desenvolvimento. |
| `status::in-progress` | `#1D4ED8` | Em implementação. |
| `status::in-review` | `#7C3AED` | Em revisão e validação. |
| `priority::high` | `#DC2626` | Impacto, risco ou urgência elevados. |
| `priority::normal` | `#64748B` | Prioridade padrão. |
| `priority::low` | `#94A3B8` | Trabalho que pode aguardar. |
| `blocked` | `#B45309` | Impedimento identificado para continuar. |

Use um tipo, uma prioridade por entrega, no máximo um estado de workflow e as áreas pertinentes. Quando a edição não garantir exclusividade de labels com `::`, remova as conflitantes explicitamente. Crie novas áreas ou providers apenas quando precisarem de filtros próprios.

## Board e estados

Prefira um board de desenvolvimento existente, com Open, as listas de status necessárias e Closed.

| Estado | Representação |
| --- | --- |
| Backlog | Open, sem label de workflow. |
| Ready | `status::ready`, entrega preparada. |
| In Progress | `status::in-progress`, responsável e trabalho efetivamente iniciado, incluindo validação e submissão pendentes. |
| In Review | `status::in-review`, resultado validado e submetido para revisão humana. |
| Done | Closed, sem label de workflow. |

O responsável mantém o estado atualizado mediante autorização. Não avance para In Review antes das verificações pertinentes nem feche antes do aceite. Confira as labels após mover cards ou editar issues. Use filtros por área e tipo para acompanhar as entregas.

Se houver impedimento, adicione `blocked`, registre motivo, dependência e próxima ação, sem mudar a etapa atual. Remova a label ao resolver o bloqueio. Feche issues abandonadas, duplicadas ou substituídas com motivo e referência, sem contabilizá-las como entregues.

## Achados e refinamentos

- Corrija regressões da entrega na mesma issue, com testes.
- Após a homologação, registre refinamentos funcionais ou de apresentação independentes na mesma milestone, associados à issue de origem, com escopo e aceite próprios. Atualize a iniciativa e a sequência de entrega.
- Durante desenvolvimento, revisão e validação, registre problemas preexistentes e melhorias transversais acionáveis (lint, formatação, arquitetura, testes, CI ou documentação) em issue de manutenção ou research, conforme a necessidade. Consulte o backlog e atualize uma issue equivalente quando existir; não duplique recursos. Informe evidência sanitizada, impacto, resultado esperado, critérios de aceite, dependências e referências à issue/MR de origem. Não associe manutenção global à milestone funcional sem necessidade de aceite.
- Quando o projeto autorizar esse cadastro automático, execute-o na identificação do achado, sem confirmação adicional. Informe IID, link, classificação e momento previsto de tratamento no resumo da etapa. Se a ferramenta não permitir cadastro, informe a pendência. Não amplie o escopo da implementação vigente; a seleção segue [planning.md](planning.md).
- Bloqueie a entrega quando o problema impedir seu aceite seguro e relacione a dependência.
- Reavalie aceite e decisões arquiteturais antes de ampliar o escopo; obtenha autorização.
- Não exponha segredos, dados privados ou logs não sanitizados.

## Definition of Ready

- [ ] Objetivo, escopo e resultado esperado claros.
- [ ] Critérios de aceite verificáveis e estratégia de validação definida.
- [ ] Dependências identificadas e resolvidas para iniciar.
- [ ] Contratos e decisões relevantes disponíveis.

A label Ready é um indicador, não prova de prontidão. Reconfirme essas condições antes de desenvolver. Uma issue em Backlog pode ser elegível se todos os critérios estiverem comprovados; para a entrega selecionada, registre a evidência e promova para Ready dentro da autorização vigente, após o preflight e antes de iniciar. Não altere escopo, prioridade ou contratos nem ignore impedimentos para justificar a promoção. Se faltarem evidências ou autorização, preserve o estado. Confirme aceite e integração das dependências quando exigidos pelo contrato, não apenas o estado Closed.

## Research e entregas sem código

- Aplique a Definition of Ready e a autorização de desenvolvimento. Defina pergunta, alternativas, critérios de comparação e evidências esperadas; realize experimentos proporcionais e seguros.
- Registre resultados, limitações, recomendação e decisões pendentes na issue, mediante autorização. Uma recomendação não equivale a decisão aprovada.
- Se o resultado não exigir artefatos versionados, não crie branch, commit ou MR artificial. Após validar as evidências, mova para In Review e solicite homologação humana.
- Quando houver artefatos que precisem ser versionados, siga desenvolvimento, validação e MR, preservando as decisões materiais para aprovação humana.
- Após aceite humano comprovado e demais critérios satisfeitos, reconcilie o estado, as dependências e a checklist da iniciativa. Não desbloqueie entregas com base em uma hipótese não aprovada.

## Definition of Done

- [ ] Aceite atendido e código, testes e documentação coerentes, quando aplicáveis.
- [ ] Verificações obrigatórias satisfeitas.
- [ ] Merge manual na branch de destino correta, gates pós-merge e validação funcional confirmados, quando aplicáveis.
- [ ] Publicação confirmada se exigida pelo aceite.
- [ ] Estado da issue e checklist da iniciativa reconciliados.

Use as referências de fechamento definidas em [merge-requests.md](merge-requests.md). Uma issue integrada à milestone pode estar concluída antes da promoção e da release quando a distribuição não integra seu aceite. Registre MR, SHA integrado e milestone; quando o GitLab não fechar automaticamente a issue, reconcilie manualmente mediante autorização e evidência, sem exigir que a alteração já esteja na main. O fechamento da issue não representa publicação nem fechamento automático da milestone. Para entregas sem código, confirme o resultado correspondente.

## Critérios de conclusão

- [ ] Recursos autorizados cadastrados ou atualizados sem duplicidade.
- [ ] IIDs, labels, milestones e vínculos verificados no GitLab.
- [ ] Estado reflete prontidão real; impedimentos registrados.

## Continuidade

Para uma issue pronta e autorizada, consulte [development.md](development.md). Para reconciliação pós-merge, consulte [integration.md](integration.md).

## Fontes oficiais

- [Labels](https://docs.gitlab.com/user/project/labels/)
- [Issue boards](https://docs.gitlab.com/user/project/issue_board/)
- [Itens relacionados](https://docs.gitlab.com/user/work_items/linked_items/)
- [Templates](https://docs.gitlab.com/user/project/description_templates/)
