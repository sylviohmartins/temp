# 07 — Integração e pós-merge

Confirme a integração realizada pelo desenvolvedor e reconcilie o planejamento com a branch de destino efetiva. Diferencie integração de issue, sincronização, promoção de milestone e promoção de release.

## Procedimento

1. Consulte a MR real: estado, destino, commit resultante, data e issues relacionadas. Não confunda aprovação com merge. Se estiver aberta, aguarde nova solicitação ou retorne à revisão.
2. Confirme que a alteração está integrada à branch de destino. Identifique a pipeline pós-merge e valide-a conforme [validation.md](validation.md), considerando as regras de seleção e o SHA correspondente.
3. Quando houver publicação automática de documentação, confirme o job de build/deploy, a revisão publicada e a disponibilidade do site ou conteúdo esperado, usando o mecanismo configurado. Build aprovado não significa site publicado. Se o acesso ao conteúdo estiver indisponível, registre a limitação.
4. Confira os critérios de aceite, a homologação aplicável de [validation.md](validation.md) e a Definition of Done. Verifique o fechamento automático das issues, quando previsto; aplique a Definition of Done de [issues.md](issues.md) ao reconciliar issues integradas em milestones. Com autorização de acompanhamento, remova estados de workflow indevidos de issues concluídas, atualize a checklist da iniciativa e registre o trabalho restante. Encaminhe refinamentos e achados conforme [issues.md](issues.md) antes de selecionar a próxima entrega.
5. Em falha pós-merge, não reverta, faça push direto ou repita publicação por conta própria. Informe impacto e evidências; proponha correção por nova MR, conforme necessidade e autorização.

## Homologação e promoção de milestone

- Confira todas as entregas obrigatórias, dependências, critérios de aceite funcionais do incremento, documentação e gates integrados. Não conte cancelamentos como entregas.
- Sincronize a base estável por MR, resolva conflitos em branch de trabalho e revalide a revisão resultante. Uma milestone pronta para promoção ainda não está publicada.
- Proponha promoção individual ou composição em release conforme [releases.md](releases.md); a promoção e o merge exigem aprovação manual. Não inicie outra entrega automaticamente.
- Feche a milestone somente quando seu objetivo e a condição de encerramento cadastrada estiverem comprovados, inclusive publicação se exigida. Solicite limpeza da branch após confirmação da promoção definitiva e ausência de MRs ou dependências pendentes; não exclua branches sem autorização específica. Se uma integração anterior tiver usado squash, confirme a equivalência do conteúdo integrado e rastreabilidade, não apenas ancestralidade do commit original; não repita esse método nas sincronizações e promoções.

## Critérios de conclusão

- [ ] Merge e revisão integrada identificados.
- [ ] Gates pós-merge aplicáveis verificados ou ausência justificada pelas regras.
- [ ] Documentação publicada confirmada, quando exigida.
- [ ] Issues, milestone e iniciativa reconciliadas ou pendências identificadas.

## Continuidade

Entregas integradas que não exigem publicação podem ser concluídas após os critérios de aceite e homologação aplicáveis. Consulte [planning.md](planning.md) para a próxima entrega, incluindo refinamentos da milestone e manutenção transversal. Se a publicação fizer parte do aceite, mantenha a issue aberta até sua comprovação. Avalie [releases.md](releases.md) para incrementos aptos à distribuição. A publicação de documentação e de artefatos pode ocorrer em eventos independentes.

## Fontes oficiais

- [Merge requests](https://docs.gitlab.com/user/project/merge_requests/)
- [Pipelines](https://docs.gitlab.com/ci/pipelines/)
- [GitLab Pages](https://docs.gitlab.com/user/project/pages/)
- [Fechamento de issues](https://docs.gitlab.com/user/project/issues/managing_issues/)
