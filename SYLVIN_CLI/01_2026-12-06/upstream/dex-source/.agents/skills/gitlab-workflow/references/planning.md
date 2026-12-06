# 02 — Planejamento

Transforme decisões aprovadas em entregas incrementais e verificáveis, sem exigir sprints, estimativas ou cerimônias desnecessárias.

## Procedimento

1. Recupere a proposta aprovada e o estado do código e backlog. Se houver decisão material pendente, retorne a [brainstorming.md](brainstorming.md).
2. Defina resultados funcionais, escopo, exclusões, contratos afetados, critérios de aceite e estratégia de validação. Inclua testes e documentação na mesma entrega quando pertinentes.
3. Divida trabalho por resultados integráveis, não por arquivos ou passos técnicos. Valide capacidades reais dos providers e introduza abstrações com consumidores reais.
4. Identifique dependências indispensáveis, referências de implementação e ordem de execução separadamente. Não transforme uma sequência conveniente ou um provider de referência em pré-requisito técnico sem evidência. Priorize por impacto, risco e dependência: alta para impedimentos ou entregas habilitadoras, normal para trabalho regular e baixa para trabalho adiável.
5. Apresente o plano para revisão e autorização antes de cadastrar ou alterar recursos.

## Iniciativas e entregas

Use uma iniciativa quando um objetivo exigir múltiplas entregas. No GitLab Free, na ausência de hierarquia nativa adequada, utilize issue com label equivalente a `type::initiative` e template do projeto. Relacione as entregas e mantenha sua checklist coerente; o fechamento de uma issue relacionada não garante atualização automática.

Crie issue própria quando houver resultado verificável que exija acompanhamento, decisão ou integração independente. Use checklist para passos internos e Tasks filhas somente quando precisarem de acompanhamento próprio. Consolide entregas redundantes; preserve identificadores existentes. Mantenha entregas futuras na iniciativa até poder detalhá-las.

## Milestones

Utilize milestone por incremento funcional com objetivo verificável, não por issue. Nomeie o resultado conforme [editorial.md](editorial.md), preservando diferenças reais de capacidade. Associe as entregas pertinentes; uma iniciativa pode abranger vários marcos e uma release vários milestones. Cadastre primeiro o incremento preparado e refine os seguintes conforme resultados e ordem aprovada. Defina datas e versões apenas quando houver base e necessidade. Não reserve versões para ordenar o desenvolvimento: milestones independentes podem terminar em ordem diferente da planejada. A versão é atribuída na preparação da publicação, conforme [releases.md](releases.md).

Em projetos com integração por milestone, associe uma branch temporária a cada milestone que exige código, usando seu IID real no projeto e um slug estável conforme [development.md](development.md). Não crie branches para agrupamentos administrativos ou entregas exclusivamente investigativas. Defina o resultado funcional, dependências entre milestones, critérios de homologação e condição de promoção; não misture escopos independentes.

## Seleção da próxima entrega

1. Resolva o projeto, milestone, iniciativa ou namespace solicitado pelos recursos reais; consulte entregas abertas e fechadas, responsáveis, dependências, branches e MRs existentes.
2. Priorize a retomada de trabalho iniciado no escopo. Consulte também entregas ativas fora do escopo para verificar a política de trabalho simultâneo do projeto. Reconcilie entregas em revisão ou integradas antes de iniciar outra. Se não houver trabalho a retomar, prossiga com a seleção quando a solicitação autorizar implementação. Se houver múltiplas retomadas incompatíveis ou impedimento nessa política, informe e interrompa a seleção.
3. Exclua iniciativas, entregas encerradas ou bloqueadas e candidatas sem dependências indispensáveis satisfeitas. Fechamento de issue ou MR aberta não comprova integração ou aceite; confirme o resultado requerido na base em que a próxima issue será desenvolvida. Se uma dependência estiver em outra milestone, verifique sua promoção à base estável ou uma estratégia explicitamente aprovada; não importe funcionalidades incompletas por conveniência. Referências e ordem recomendada não são bloqueios por si sós.
4. Avalie a Definition of Ready de [issues.md](issues.md) tanto nas issues Ready quanto nas issues em Backlog; a label não substitui a evidência nem sua ausência exclui uma candidata por si só. Se a evidência de uma dependência ou decisão necessária estiver indisponível, não presuma prontidão.
5. Priorize refinamentos decorrentes da homologação da milestone vigente antes das demais issues planejadas e de sua promoção. Após concluir e publicar a milestone, trate o backlog de manutenção transversal identificado durante a entrega antes de iniciar outra milestone funcional; quando houver research, conclua o diagnóstico e planeje as correções necessárias em entregas próprias. Se um refinamento ou manutenção prioritária não estiver elegível, informe o impedimento e resolva-o antes de avançar para trabalho funcional subsequente. Não ignore dependências nem a autorização de implementação. Entre as demais candidatas elegíveis, ordene por prioridade (alta, normal, baixa), depois pela sequência aprovada na iniciativa, quando comparável, e por IID crescente como desempate. Use prioridade normal quando essa for a convenção para ausência de prioridade; não altere labels para justificar a escolha. Ordens ou prioridades conflitantes exigem esclarecimento quando alterarem a decisão.
6. Selecione uma entrega por ciclo, salvo política explícita diferente. Informe a escolha e sua justificativa. Se a issue selecionada estiver em Backlog, confirme e atualize sua prontidão conforme [issues.md](issues.md) antes de iniciar, somente com autorização e preflight satisfeitos. Se nenhuma estiver elegível, informe os impedimentos sem iniciar outra entrega fora do escopo.

Para uma issue indicada diretamente, avalie sua prontidão e a política de trabalho simultâneo sem substituí-la silenciosamente por outra.

## Critérios de conclusão

- [ ] Proposta aprovada traduzida em entregas proporcionais.
- [ ] Escopo, aceite, dependências, prioridade e validação definidos.
- [ ] Milestones justificados, critérios de homologação e promoção definidos, dependências entre incrementos conhecidas e entregas futuras delimitadas.
- [ ] Plano revisado e autorização de cadastro conhecida.

## Continuidade

Com autorização, consulte [issues.md](issues.md). Revise o backlog antes de cada incremento e limite trabalho simultâneo; em desenvolvimento individual, prefira uma issue em implementação por vez.

## Fontes oficiais

- [Planejamento](https://docs.gitlab.com/user/get_started/get_started_planning_work/)
- [Epics](https://docs.gitlab.com/user/group/epics/)
- [Tasks](https://docs.gitlab.com/user/tasks/)
- [Milestones](https://docs.gitlab.com/user/project/milestones/)
