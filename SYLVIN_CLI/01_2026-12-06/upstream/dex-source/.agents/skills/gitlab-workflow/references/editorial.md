# Padrão editorial

Aplique esta referência ao escrever ou revisar propostas, planejamento, recursos do GitLab e comunicações de entrega. Preserve o idioma e as convenções do projeto; prefira português brasileiro para textos e identificadores técnicos em seu idioma original quando esse for o padrão adotado.

Use terminologia de engenharia: revisão de código, aprovação da MR e merge manual. Descreva o estado vigente nas instruções permanentes; registre histórico e evidências em issues, MRs e commits.

## Princípios

- Escreva para leitura rápida por pessoas técnicas e não técnicas, além de agentes: frases curtas, voz ativa, termos precisos e resultado verificável. Comece pelo problema ou benefício em linguagem natural; detalhe os contratos técnicos depois. Explique siglas e termos de domínio quando indispensáveis à compreensão. Evite traduções artificiais de identificadores técnicos.
- Mantenha títulos específicos, suficientemente descritivos e consistentes; prefira a menor extensão que comunique o resultado sem ambiguidade. Não repita tipo, prioridade, estado, milestone ou IID que a interface já exibe.
- Separe intenção, escopo, aceite e evidência: motivo, limites, comportamento esperado e resultado comprovado, respectivamente.
- Use listas para itens independentes, tabelas para comparações e checklists para condições verificáveis. Use `details` e `summary` para detalhes opcionais extensos, nunca para ocultar requisitos, riscos ou impedimentos.
- Omita seções opcionais vazias, placeholders, histórico de refatorações sem relevância e regras já documentadas. Referencie fontes existentes em vez de reproduzi-las.
- Preserve o propósito de cada documento. O README geral apresenta o projeto, arquitetura, convenções, desenvolvimento e contribuição; detalhes de implementação ou aceite de uma entrega pertencem à issue, MR, código e testes. Documentação do produto descreve o comportamento público disponível, não planejamento interno.
- Não invente identificadores, resultados, dependências, versões ou prazos. Diferencie proposta de decisão e evidência de expectativa; sanitize dados sensíveis.

## Planejamento e backlog

Quando houver namespaces ou domínios estáveis, prefira o padrão visual `[Área] Ação e resultado` ou `[Área] Contexto | Ação e resultado`. Use a área principal entre colchetes e o separador ` | ` apenas quando houver um contexto distintivo, como provider ou capacidade. Preserve a capitalização dos nomes próprios e a convenção de exibição do projeto. Não empilhe prefixos, repita a área no texto ou acrescente separadores decorativos. Para recursos sem área relevante, use título natural sem prefixo. O padrão de exibição não altera labels, comandos, branches ou commits.

Exemplos: `[App] Implantação multiplataforma`, `[Health] HTTP | Verificar disponibilidade`, `[Logs] Buscar eventos por período`.

| Recurso | Título | Conteúdo |
| --- | --- | --- |
| Iniciativa | [Área] Objetivo abrangente | Objetivo, escopo e exclusões, entregas vinculadas, conclusão do conjunto. |
| Milestone | [Área] Contexto \| Incremento funcional | Resultado esperado e condição de encerramento; não replique as issues associadas. |
| Feature, Task, Maintenance | [Área] Contexto \| Ação e resultado | Objetivo, escopo se necessário, aceite verificável, validação e referências pertinentes. |
| Bug | [Área] Comportamento incorreto | Problema e impacto, esperado, reprodução, evidências e aceite da correção. |
| Research | [Área] Questão a investigar | Questão, restrições, evidências e resultado esperado da investigação. |

O contexto separado por ` | ` é opcional; prefira omiti-lo quando não agregar distinção. Use os templates vigentes. A iniciativa descreve o resultado global; o milestone descreve o incremento; a issue detalha uma entrega. Evite repetir a mesma lista nos três níveis. Não enumere artificialmente títulos para indicar ordem de execução; use dependências e milestone. Não inclua termos como Feature, Task, P1 ou Ready quando já representados por metadados.

### Títulos de milestones

Nomeie o resultado funcional do incremento, não sua posição na sequência nem uma categoria genérica. Expresse as capacidades principais em linguagem natural e use termos técnicos reconhecidos quando acrescentarem precisão. Explique termos indispensáveis na descrição; não prometa uma capacidade sem suporte confirmado. Mantenha simetria entre incrementos equivalentes e destaque diferenças relevantes. Exemplo: `[App] Render | Implantação de aplicações, acompanhamento e rollback`. Nomeie backup e recuperação quando esse for o mecanismo previsto, sem pressupor rollback nativo. Avalie a leitura do título isoladamente na listagem ou no board. Evite nomes como `Primeiro incremento`, `Melhorias` ou `Implementação` sem resultado identificável.

### Descrições que agregam valor

Abra com uma ou duas frases que permitam entender a necessidade, o impacto e o resultado esperado sem conhecer a discussão original. Não comece pela lista de classes ou comandos. Em seguida, detalhe somente os limites e contratos necessários para execução e revisão. Preserve condições de segurança, compatibilidade, capacidades do provider e dependências reais. Não simplifique a ponto de eliminar requisitos. Use exemplos concretos quando esclareçam o comportamento, não como preenchimento.

### Critérios de aceite e referências

- Descreva efeitos observáveis em vez de atividades genéricas como implementar, testar ou revisar. Explicite condições de erro, segurança e compatibilidade quando relevantes.
- Use uma checklist por conjunto de critérios; a seção Validação informa como comprová-los, sem repetir os critérios nem afirmar testes ainda não realizados.
- Use referências reais (`#IID`, `!IID`, links ou caminhos) e indique a finalidade: iniciativa, dependência, contrato ou evidência. Uma relação associativa não implica dependência. Distinga dependência técnica indispensável, referência de implementação e ordem recomendada; indique a direção e a finalidade de cada vínculo. Para uma dependência ainda não cadastrada, identifique a capacidade necessária sem inventar IID.
- Não transforme requisitos de qualidade globais em checklists repetidas em todas as issues; cite-os apenas quando houver exigência específica da entrega.

## Branches, commits e merge requests

Siga o README e a política de contribuição do projeto. Não introduza uma convenção concorrente.

- Branch: use finalidade, IID quando previsto e descrição curta, sem espaços, com hífens. Consulte [development.md](development.md) para a matriz e nomenclatura de milestones. Não derive nomes de labels mecanicamente; respeite a natureza da alteração.
- Commit: quando adotado Conventional Commits, use tipo correto, escopo pertinente e verbo no presente. Represente uma alteração coerente; detalhe motivação ou incompatibilidade no corpo somente quando necessário.
- MR: prefira título no padrão de contribuição do projeto; na ausência de padrão, use o mesmo estilo de Conventional Commits para identificar a mudança realizada. Não repita IID, tipo e escopo desnecessariamente; preserve a rastreabilidade na branch e nas referências.
- Descrição da MR: apresente a necessidade, o resultado entregue, a validação consolidada e os impactos relevantes. Escreva para quem precisa entender e revisar a entrega sem conhecer sua implementação. Descreva capacidades e comportamentos observáveis; em manutenção, explicite o benefício de engenharia. Não inventarie arquivos, classes, funções, commits, parâmetros internos ou detalhes já disponíveis no diff e nos relatórios. Referencie a pipeline, o QA e as issues pertinentes. Destaque limitações, riscos e verificações pendentes que afetem a decisão; não esconda ressalvas para obter concisão. Em promoções, identifique milestones validadas, escopo efetivo e versão quando definida; em sincronizações, identifique a base e o propósito.
- Use `Closes #IID` apenas nas condições de [merge-requests.md](merge-requests.md); para entrega parcial ou aceite posterior, use `Refs #IID`, `Related to #IID` ou referência simples. Confira referências de fechamento geradas automaticamente e mensagens de commit.

## Comentários e release notes

Comentários devem comunicar uma decisão, impedimento, evidência ou ação necessária. Informe contexto somente quando não estiver disponível no recurso; mencione responsável ou próxima ação quando pertinente. Evite repetir descrições, relatórios ou mensagens de progresso sem informação nova. Para registros de QA, use [qa.md](qa.md).

Release notes descrevem o que foi disponibilizado, não o histórico interno de commits. Agrupe funcionalidades, correções e mudanças incompatíveis quando existirem. Informe migração, limitações e referências relevantes. Não apresente entrega integrada como publicada antes da confirmação.

## Revisão editorial

- [ ] Título identifica área, contexto quando útil e resultado sem redundância.
- [ ] Uma pessoa que não participou da discussão entende a necessidade e o resultado; o texto contém somente seções úteis e referências reais.
- [ ] Escopo e aceite são distintos; critérios são observáveis.
- [ ] Estados, evidências e dependências correspondem ao contexto confirmado.
- [ ] Convenções do projeto, segurança e rastreabilidade preservadas.

## Fontes oficiais

- [Templates](https://docs.gitlab.com/user/project/description_templates/)
- [GitLab Flavored Markdown](https://docs.gitlab.com/user/markdown/)
- [Work items](https://docs.gitlab.com/user/work_items/)
- [Conventional Commits](https://www.conventionalcommits.org/pt-br/v1.0.0/)
