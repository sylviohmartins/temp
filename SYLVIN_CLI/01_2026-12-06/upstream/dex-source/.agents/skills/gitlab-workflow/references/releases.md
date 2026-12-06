# 08 — Releases

Disponibilize versões por incremento conforme a política do projeto, com decisão humana e evidências de distribuição.

## Preparação

1. Consulte README, política de versões, tags, releases, milestones, branch estável e CI/CD. Identifique milestones homologadas e pendências; não exija release por issue nem reserve versões por milestone. A ordem de publicação depende das entregas prontas, não da ordem de início.
2. Defina o escopo a promover e proponha versão a partir da última publicação confirmada, compatibilidade e convenções, release notes e eventuais migrações. Serialize promoções à main, confira tags e releases existentes e reavalie a versão se outra publicação ocorrer primeiro. Aplique o [padrão editorial](editorial.md) às release notes; não apresente propostas como entregues.
3. Obtenha autorização específica para preparar a versão. Para uma milestone única, a promoção direta à main pode ser suficiente; para composição de múltiplas milestones ou estabilização específica, crie `release/vMAJOR.MINOR.PATCH` a partir da main atualizada, integre somente milestones homologadas por MRs humanas e valide o conjunto. Atualize VERSION, changelog e demais metadados apenas nesta preparação, mediante alteração revisada e autorizada. Siga a matriz de [development.md](development.md), validação, MR e merge humano. Confirme a correspondência entre versão, tag pretendida e commit integrado à main. Antes da promoção, valide o contexto simulado da tag sem criá-la: no Dex, `mise run ci quality:ci` simula também a tag de VERSION nas branches de preparação e promoção de release com destino registrado. A simulação não substitui a validação do empacotamento real. Nunca publique a partir de milestone ou release não integrada.

## Publicação

1. Antes de criar tag ou acionar distribuição, confirme autorização específica para o efeito, versão e revisão, proteções vigentes e ausência de conflito com tags, pacotes ou releases existentes. Use o mecanismo oficial do projeto; se indisponível, oriente a execução humana.
2. Consulte a pipeline da tag ou do evento de distribuição. Aplique [validation.md](validation.md), confirmando todos os gates obrigatórios na revisão correta, inclusive quando dependências do tipo `needs` permitem execução antecipada.
3. Confira empacotamento, artefatos e checksums. Não acione job de publicação apenas porque está disponível ou porque a pipeline aparece verde. Exija decisão humana de publicar; execute somente a ação específica autorizada e permitida, ou indique o acionamento manual pelo desenvolvedor.
4. Confirme o resultado real do job de publicação, release, versão, links, pacotes e integridade dos artefatos conforme o mecanismo vigente. Distinga artefato temporário de pipeline de pacote distribuído. Verifique documentação publicada separadamente quando exigida, conforme [integration.md](integration.md).

## Falhas e encerramento

Em falha parcial, consulte o estado remoto antes de repetir. Não sobrescreva tags, pacotes ou releases; não apague recursos para forçar nova publicação. Informe o que foi publicado, o que falta e a recuperação proposta.

Com autorização de acompanhamento, encerre issues cujo aceite dependia de publicação agora comprovada. Feche milestones quando seus objetivos estiverem atendidos e a publicação, se exigida, confirmada. Registre a versão efetivamente publicada e suas milestones; a limpeza das branches exige autorização específica. Após mudança na main, sincronize as milestones ainda ativas por MRs humanas antes de prosseguir quando a base afetar o trabalho. Atualize a iniciativa sem contar trabalho cancelado como entregue. Registre bugs pós-release com versão, impacto e reprodução; proponha hotfix quando a urgência justificar.

## Critérios de conclusão

- [ ] Versão, revisão integrada, tag e gates correspondentes confirmados.
- [ ] Publicação especificamente autorizada e resultado efetivo verificado.
- [ ] Artefatos, integridade, release notes e documentação exigida confirmados.
- [ ] Issues, milestones e iniciativa reconciliados ou pendências identificadas.

## Fontes oficiais

- [Releases](https://docs.gitlab.com/user/project/releases/)
- [Generic packages](https://docs.gitlab.com/user/packages/generic_packages/)
- [Tags protegidas](https://docs.gitlab.com/user/project/protected_tags/)
- [GitLab CLI](https://docs.gitlab.com/cli/)
- [REST API](https://docs.gitlab.com/api/rest/)
