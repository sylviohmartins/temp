# 06 — Merge requests e revisão

Submeta uma alteração validada para revisão do desenvolvedor, sem executar sua aprovação ou integração.

## Preparação e abertura

1. Confirme a entrega, a branch, a autorização de commits, push e MR e os critérios de conclusão local de [validation.md](validation.md). Revise o diff staged integral e a correspondência entre o conteúdo validado e o conteúdo a publicar; não inclua arquivos não revisados. Se o conteúdo mudar, repita verificações afetadas antes de publicar.
2. Registre commits coerentes conforme as convenções do projeto. Preserve Conventional Commits quando adotado; não inclua alterações, segredos, caches ou relatórios alheios à entrega. Confirme o SHA e o conteúdo do commit.
3. Faça push sem force somente na branch de trabalho autorizada. Confirme SHA e conteúdo remoto; se a ferramenta não permitir sincronização segura, siga [development.md](development.md).
4. Consulte MRs existentes da branch e issue antes de criar outra; reutilize a MR pertinente. Confirme destino pela matriz de [development.md](development.md), não pela branch padrão presumida. Distinga MR de issue, sincronização, promoção de milestone e composição/promoção de release. Abra como Draft quando houver gates remotos pendentes, trabalho conhecido ou revisão antecipada autorizada. Mantenha Draft até os critérios de prontidão serem comprovados; não exponha uma MR como pronta antes da validação exigida.
5. Use o template vigente e o [padrão editorial](editorial.md). Use `Closes #IID` apenas quando o destino e a configuração efetivamente permitirem fechamento automático e o merge concluir todos os requisitos sem depender de publicação ou validação posterior. Em MRs para milestone, prefira `Refs #IID` e reconcilie o fechamento após integração conforme [issues.md](issues.md); não presuma o fechamento automático fora da branch padrão. Para entregas parciais, use referência sem fechamento. Confira também padrões de fechamento nos commits.
6. Consulte a pipeline da MR e aplique [validation.md](validation.md). Identifique o SHA atual, gates, resultados e pendências. Corrija falhas dentro do escopo e revalide novos commits.

## Revisão

- Remova Draft e mova a issue para In Review somente quando os critérios locais e remotos de [validation.md](validation.md) estiverem satisfeitos. Se não houver pipeline esperada, registre a justificativa pelas regras vigentes. Se houver retrabalho, retorne a In Progress e mantenha ou restaure Draft conforme aplicável; confirme ambas as transições.
- Apresente diff, aceite, segurança, testes, riscos e pontos de atenção para revisão. Apresente os casos de QA aplicáveis conforme [qa.md](qa.md). Não declare a MR pronta diante de falha obrigatória ou evidência pendente.
- Respeite método de merge, squash, proteção da branch e exigências de pipeline e discussões do projeto. Nas sincronizações e promoções, aplique a política de ancestralidade de [development.md](development.md). Não trate aprovações voluntárias no Free como gates obrigatórios.
- O agente pode analisar discussões e aplicar ajustes autorizados, mas não resolve discussões em nome do revisor sem confirmação. Os limites de aprovação, merge e push do SKILL.md permanecem vigentes.

## Registro de QA

Use [qa.md](qa.md) e [assets/qa-report.md](../assets/qa-report.md). Mantenha a descrição conforme [editorial.md](editorial.md), com o resultado consolidado dos gates e link para o comentário de QA quando disponível. Atualize esse vínculo após registrar o QA. A descrição comunica a entrega; o comentário comprova os comportamentos; a pipeline e seus artefatos detalham as verificações técnicas. Não reproduza os casos, métricas detalhadas ou anexos nesses outros registros.

Publique um comentário por conjunto de casos, fase e revisão. Consulte registros existentes antes de criar ou atualizar; preserve evidências de execuções anteriores e diferencie reexecuções. Não duplique comentários por caso nem misture revisões. Envie anexos conforme [tooling.md](tooling.md).

## Gate pré-commit

- [ ] Critérios de conclusão local satisfeitos; diff integral e staged conferidos.
- [ ] Branch autorizada, escopo e mensagem coerentes; ausência de arquivos indevidos.

## Gate de submissão

- [ ] Commit e branch remota correspondem à alteração validada; SHA confirmado.
- [ ] MR rastreável, sem duplicidade, com origem, destino, milestone/versão quando aplicável, descrição e referências corretas.
- [ ] Draft mantido enquanto houver gates pendentes.

## Gate de prontidão

- [ ] Gates aplicáveis da revisão atual comprovados; resultados opcionais e riscos avaliados.
- [ ] MR sem Draft e issue em In Review, estados confirmados.
- [ ] Entrega submetida para aprovação e merge manuais.

## Checkpoint de retomada

Registre issue, milestone, branches de origem e destino, SHA, MR, pipeline, estado confirmado, verificações concluídas e pendentes e próxima ação, conforme aplicável, nos recursos autorizados e no resumo da execução. Não crie recursos artificiais para armazenar checkpoints. Ao retomar, consulte o estado real e invalide evidências que não correspondam ao conteúdo atual.

## Continuidade

Encerre a implementação autônoma na MR pronta para revisão. Se a pipeline ainda estiver em execução, informe a pendência sem simular aprovação. Mediante nova solicitação, acompanhe a revisão, trate ajustes autorizados ou, após merge manual confirmado, consulte [integration.md](integration.md).

## Fontes oficiais

- [Merge requests](https://docs.gitlab.com/user/project/merge_requests/)
- [Aprovações](https://docs.gitlab.com/user/project/merge_requests/approvals/)
- [Configurações](https://docs.gitlab.com/user/project/settings/)
- [Fechamento de issues](https://docs.gitlab.com/user/project/issues/managing_issues/)
- [Conventional Commits](https://www.conventionalcommits.org/pt-br/v1.0.0/)
