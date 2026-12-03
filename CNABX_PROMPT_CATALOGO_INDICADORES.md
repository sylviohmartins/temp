# PROMPT MESTRE — CNABX | Catálogo de indicadores e aba Informações

**Versão:** 1.0 · **Natureza:** prompt independente e executável · **Idioma:** português do Brasil.

> Execute este prompt no contexto do projeto existente. Ele complementa, mas não substitui nem depende da execução prévia do prompt de identidade visual CNABX. Não é uma autorização para modificar produção, ampliar permissões ou expor dados corporativos. As ilustrações e os exemplos de estrutura neste documento não representam regras de negócio reais.

## 1. Missão, escopo e resultado esperado

Atue como especialista em engenharia de software, engenharia de dados, análise de negócio, AWS QuickSight (Amazon Quick Sight), Athena, SQL, observabilidade, UX/UI, arquitetura da informação, documentação técnica e testes. Use o contexto, os recursos e as ferramentas autorizadas já disponíveis ao agente. Sua missão é transformar a aba **Informações** do dashboard existente em uma referência operacional objetiva, confiável e fácil de consultar, associada a todos os indicadores exibidos.

Execute de ponta a ponta, em ciclo fechado: **descobrir → inventariar → rastrear → compreender → verificar → projetar → implementar → testar → corrigir → revalidar → documentar**. Não se limite a sugerir um layout ou elaborar descrições genéricas. A profundidade da investigação deve ser proporcional à complexidade da regra; a concisão da interface não reduz a obrigação de investigar.

Entregue um único dashboard preservado, com identificadores numéricos discretos nos indicadores, catálogo navegável na aba Informações, explicações fiéis às regras implementadas, fluxos visuais apenas quando agregarem compreensão e documentação técnica rastreável no ambiente autorizado. Não altere a regra de negócio para adequá-la à explicação. Se houver divergência entre regra esperada e implementada, registre-a separadamente para decisão do responsável.

## 2. Restrições e integração com o projeto existente

- Descubra a estrutura real do repositório, as skills/configurações autorizadas, o CLI, as convenções de código, a análise editável, o dashboard publicado e suas dependências; não suponha conta, região, nomes, IDs, caminhos, produtos, quantidade de indicadores ou arquitetura.
- Preserve abas, layout funcional, filtros, parâmetros, ações, permissões, RLS/CLS, granularidade, consultas, datasets, valores, atualização, desempenho e identidade visual existente. Não crie um dashboard por produto ou por tema.
- Respeite a marca CNABX, prefixo `cnabx_` (ou `cnabx-` onde necessário), e assinatura `by SylvIN` somente no ponto estratégico autorizado já definido. Não repita a assinatura na aba Informações ou em cada card.
- Integre-se ao design system efetivamente vigente. Como referência de compatibilidade com o prompt de identidade v1.4: fundos uniformes #0D0D0D (Dark) e #FFFFFF (Light), laranja #FF6200 e azuis funcionais por tema; borda e número principal do KPI com a mesma cor, números principais em negrito. Não redesenhe os temas nem acrescente preenchimentos decorativos, gradientes ou barras laterais. Se o tema já tiver evoluído, preserve a configuração mais recente autorizada.
- Não dependa de HTML/CSS injetado, DOM manipulado, extensões, sites públicos para servir diagramas ou serviços externos não autorizados. Não exponha dados de clientes, credenciais, ARNs sensíveis, SQL proprietário, logs ou screenshots reais em repositórios públicos.
- Priorize leitura e exportação de definições antes de qualquer alteração. Limite consultas a escopos, períodos e custos aprovados, sem DDL/DML nem alteração de fontes de produção. Não publique em produção sem aprovação específica. Preserve baseline e rollback.

## 3. Inventário completo e identificação visual

### 3.1 Descoberta

Inspecione todas as folhas operacionais reais, inclusive Visão geral, Arquivos, Lotes, Detalhes, Retornos e quaisquer outras existentes. Examine visuais ocultos por parâmetros, drill-downs, variações por produto, cards agrupados, valores secundários dentro do mesmo visual, tabelas, gráficos, indicadores de tempo/atualização, percentuais, volumes, erros e estados vazios. Compare a definição com a renderização para detectar elementos ausentes ou sobrepostos.

O escopo de numeração abrange **cada indicador semanticamente independente**, mesmo quando vários valores compartilham o mesmo quadradinho. Numere gráficos e tabelas por visual ou métrica conceitual quando necessário à interpretação; não numere cada linha de dados, célula, ponto de gráfico, ícone, botão ou rótulo decorativo. Documente filtros e controles no catálogo quando alterarem o significado dos indicadores, sem obrigatoriamente dar a eles uma etiqueta numérica. Exclua a própria aba Informações da geração recursiva de IDs. Registre toda exclusão e sua justificativa; nenhuma métrica real deve ficar sem referência por estar em um card pequeno.

### 3.2 Contrato de IDs

- Use uma sequência global estável por dashboard, iniciando em `01`, `02`, ... `09`, `10`, ... `99`, `100` etc. Não reinicie por folha, seção ou produto; não use IDs como valores de métrica.
- Para a primeira atribuição, siga a ordem das folhas e a ordem natural de leitura (esquerda para direita, cima para baixo), respeitando grupos e subindicadores. Mantenha o ID como string, preservando zeros à esquerda.
- Cada ocorrência documentável recebe um ID visual único. Se o mesmo conceito for repetido em duas folhas, mantenha IDs de ocorrência distintos vinculados a uma única regra canônica quando a equivalência de cálculo, filtros, granularidade e contexto tiver sido verificada. Se as regras diferirem, trate-as como conceitos distintos mesmo com títulos iguais.
- Crie um registro persistente, versionado e independente do layout, usando chaves semânticas e IDs estáveis de folha/visual/campo quando disponíveis. Reordenar, renomear rótulos ou mudar tema não deve renumerar. Novos indicadores recebem o próximo ID disponível; IDs aposentados ficam reservados com histórico. Não reutilize números removidos nem derive IDs do índice atual de uma lista.
- Valide unicidade, cobertura, integridade referencial e estabilidade em duas execuções. Não gere referências falsas quando faltarem recursos ou permissões: preserve o ID, indique a lacuna e registre o bloqueio.

### 3.3 Posicionamento e visual

Exiba o identificador pequeno no canto superior direito de cada card/indicador, inclusive subindicadores. Use cor neutra legível por tema, sem caixa preenchida, sem ícone ou moldura adicional, sem competir com o número principal. Sugestão: 12–14 px, peso normal/médio, recuo de 6–8 px, sujeito à capacidade nativa e à leitura real. Não altere a cor, tamanho ou peso definidos para o KPI principal. O ID deve permanecer legível, inclusive com zoom, telas menores, rótulos longos e menus nativos. Reserve espaço para evitar colisão com menu, título e valor.

Priorize a formatação nativa do visual e do layout. Investigue `KPIVisual`, título/subtítulo, caixas de texto (`SheetTextBox`), layout free-form e regras de renderização. Não suponha que uma caixa de texto possa ser sobreposta ou alinhada em todo tipo de layout. Se o canto superior direito não for viável sem quebra de responsividade, use como fallback o ID no final do título (`Processamento pendente · 04`) ou imediatamente junto ao rótulo do subindicador; preserve legibilidade e acesso ao menu. Documente a exceção e demonstre o resultado.

Inclua uma instrução curta uma única vez na folha inicial ou em local global: “Consulte Informações pelo número do indicador.” Caso ações nativas permitam navegação e seleção do ID sem alterar filtros existentes, implemente e teste. Não presuma que um texto decorativo seja clicável.

## 4. Investigação obrigatória das regras reais

### 4.1 Cadeia de evidências

Para cada indicador, percorra a cadeia de dependências relevante, da apresentação à origem, até o limite autorizado:

1. Dashboard publicado e análise editável: compare versões e identifique folha, visual, campo, agregação, dimensões, nível de cálculo, expressões, filtros locais/globais, parâmetros, controles, ações e formatações condicionais. Use APIs como `DescribeDashboardDefinition`, `DescribeAnalysisDefinition` e `DescribeDataSet` conforme SDK, edição e acesso reais.
2. Dataset: examine fonte física/lógica ou modelo de preparação disponível na versão em uso, Custom SQL, campos calculados, joins, cardinalidade, transformações, filtros, segurança de linha/coluna, modo SPICE ou consulta direta e atualização/ingestão.
3. Athena/Glue e fontes subjacentes: examine SQL versionado, views, CTEs, CASE, predicados, chaves, deduplicação, partições, intervalos temporais e códigos de status. Use `SHOW CREATE VIEW`, `DESCRIBE VIEW` e metadados autorizados quando aplicável. Siga views encadeadas, sem inferir regra pelo nome de coluna.
4. Origem de negócio: quando necessário e permitido, inspecione documentação, código de produtores/consumidores, enums, transições de estado, eventos, contratos, jobs e processamento. Distingua estado armazenado, estado derivado pelo SQL e interpretação operacional. Não invente o ciclo de vida se a origem não estiver acessível.
5. Validação: reproduza o cálculo com amostra sanitizada, fixture ou consulta autorizada de baixo custo, mantendo o mesmo recorte, filtros, timezone, versão, identidade de acesso e instante de atualização. Não compare SPICE desatualizado com consulta direta sem controlar essa diferença.

Examine, quando materiais: unidade contada (arquivo, lote, detalhe, pagamento, evento), `COUNT` versus `COUNT DISTINCT`, somas, duplicações de join, nulos, zero, ausência de dados, valores inválidos, status desconhecidos, inclusões/exclusões, agrupamentos, reprocessamentos, eventos fora de ordem, último status versus histórico, atrasos de ingestão, limites temporais inclusivos/exclusivos, timezone, janela de carga, freshness, arredondamento, denominadores de percentuais e sobreposição de categorias. Não presuma que subtotais sejam mutuamente exclusivos ou somem ao total. Não confunda contagem de registros com contagem de entidades únicas.

### 4.2 Classificação da confiabilidade

- `validado`: regra rastreada a evidências e reconciliada por teste, consulta ou fixture adequada.
- `parcial`: definição ou origem identificada, mas uma dependência, cenário ou reconciliação permanece pendente.
- `bloqueado`: acesso/definição insuficiente para explicar a regra com segurança.
- `não aplicável`: verificação específica irrelevante para aquele tipo de indicador, com justificativa.

Registre evidências por etapa (artefato, versão/commit, objeto/campo, localização, data, teste e resultado), sem publicar conteúdo restrito. Não use apenas o título, tooltip, opinião ou resposta de IA como fonte da regra. Se documentação e execução divergirem, descreva separadamente a regra observada e a alegada, com impacto e responsável. Não silencie divergências nem altere o cálculo. No catálogo de usuário, sinalize discretamente explicações não confirmadas, em vez de dar certeza artificial.

## 5. Arquitetura de informação — aba Informações

Proponha e implemente a menor estrutura que permita encontrar uma resposta rapidamente. A aba deve ser útil para o leitor operacional sem exigir conhecimento de SQL ou leitura de um manual inteiro. Preserve o conteúdo útil já existente (grade de execução, limites confirmados, atualização, alertas etc.) e integre-o sem duplicação.

### Camada 1 — índice e consulta rápida

- Cabeçalho simples `CNABX | Informações`, sem repetir a assinatura autoral. Uma frase de orientação e um seletor/pesquisa por número ou nome, se suportados.
- Agrupe por domínio/folha real (Arquivos, Lotes, Detalhes, Retornos, Atualização etc.). Mostre uma lista ou tabela compacta: **ID | Indicador | O que representa**. Permita distinguir contextos quando nomes se repetem.
- Se houver muitos indicadores, priorize seleção por ID e grupo, evitando centenas de cards simultâneos. O catálogo de definições não deve ser filtrado acidentalmente por período, cliente, produto ou status dos dados operacionais; se houver definições dependentes de produto, disponibilize a variante de maneira explícita. Não desative filtros operacionais nas outras folhas.

### Camada 2 — detalhe sob demanda

Para o indicador selecionado, siga um template compacto. Campos obrigatórios na UI: ID, nome, o que mede e quando entra. Inclua os demais somente se alterarem a interpretação. As metas de extensão são orientações, não limites que justifiquem omitir regra material.

| Campo | Conteúdo | Extensão desejada |
|---|---|---|
| ID + nome | Mesmo número e rótulo do dashboard, com contexto se necessário | 1 linha |
| O que mede | Unidade, significado e recorte relevante | 1 frase, até ~25 palavras |
| Quando entra | Condição real que inclui a entidade no cálculo | 1–2 frases, até ~40 palavras |
| Quando não entra | Exclusões ou diferenças que realmente confundem | 1 frase, quando relevante |
| Como é calculado | Contagem distinta, soma, taxa, duração, etc.; fórmula curta se útil | 1 linha, quando agrega |
| Como interpretar | O que zero, ausência, pendência ou desvio significa e o que verificar | 1 frase, quando relevante |
| Fluxo | Diagrama curto, quando explicar decisão/estado/origem melhor que texto | Sob demanda |
| Referência técnica | Link autorizado ou chave de regra para documentação profunda | 1 linha discreta |

Exemplo de estrutura (não é regra real e não deve ser publicado como definição):

```text
04 — Processamento pendente
O que mede: [unidade e recorte efetivamente verificados].
Quando entra: [predicado e condição de estado comprovados].
Quando não entra: [exclusão material, se existir].
Como é calculado: [agregação, chave e janela reais].
Como interpretar: [orientação comprovada; sem inventar SLA].
```

Não use o termo “pagamento pendente” como sinônimo de “arquivo pendente” sem verificar a entidade real. Diferencie, por exemplo, aguardando processamento, processamento em curso, finalizado com erro e retorno ainda não emitido quando esses estados existirem de fato. O rótulo pode ser insuficiente para distinguir etapas; a explicação deve resolver essa ambiguidade.

### Camada 3 — FAQ operacional

Crie perguntas curtas baseadas em dúvidas reais observadas nos indicadores, na documentação existente e nas ambiguidades encontradas durante a investigação. Exemplos de perguntas candidatas (não respostas): “Por que o total pode diferir da soma dos estados?”, “Qual a diferença entre pendente e em processamento?”, “Um arquivo com erro pode ser contado como concluído?”, “Zero significa que não há ocorrências ou que não há dados?”, “Quando os dados são atualizados?”, “Como os filtros afetam os totais?”, “O que acontece no reprocessamento?”. Se uma pergunta não se aplicar à implementação real, descarte-a. Respostas de 1–3 frases, com referências aos IDs pertinentes; remeta ao detalhe sem repetir o conteúdo. Não invente SLA, horário de carga, procedimento de incidente ou canal de suporte. Priorize as dúvidas com maior impacto operacional.

### Camada 4 — documentação técnica aprofundada

Mantenha detalhes de linhagem, SQL/expressões, testes, exceções, decisões e evidências no repositório corporativo autorizado ou documentação existente, com controle de acesso. Não coloque SQL integral na UI, não exponha metadados restritos e não use links que o leitor autorizado não consiga acessar. Se não houver local de documentação autorizado, entregue os artefatos somente no ambiente permitido e informe o bloqueio.

## 6. Visualizações inteligentes — Mermaid e alternativas

Escolha o menor artefato capaz de explicar a regra. Use texto ou uma tabela antes de criar um diagrama redundante. Agrupe fluxos compartilhados e referencie IDs relacionados, sem gerar uma figura por indicador por obrigação. Cada indicador continua tendo explicação individual mesmo quando referencia um diagrama comum.

| Natureza da regra | Representação preferida | Quando não usar |
|---|---|---|
| Contagem/soma direta | Texto e fórmula curta | Fluxograma de uma operação simples |
| Predicados de inclusão/exclusão | Fluxograma com decisões ou tabela de decisão | Se uma frase explica completamente |
| Estados e transições reais | Diagrama de estados | Se só há snapshot sem transições comprovadas |
| Sequência de serviços/eventos | Diagrama de sequência ou fluxo por responsabilidade | Se a origem não foi rastreada |
| Taxa, percentual ou composição | Fórmula e tabela de numerador/denominador | Gráfico estático sem valor explicativo |
| Idade da carga, atraso e janela | Linha temporal simples ou fórmula com timestamps | Inventar periodicidade ou ordem causal |
| Origem e transformação do dado | Fluxo de linhagem compacto | Mostrar todos os componentes internos sem necessidade |
| Regras com múltiplas combinações | Tabela de decisão, com nulos e casos-limite | Fluxograma excessivamente ramificado |

Use Mermaid como fonte versionada de diagramas, quando compatível com a documentação autorizada. Exemplo **somente estrutural**, sem representar uma regra do CNABX:

```mermaid
flowchart TD
    accTitle: Modelo genérico de decisão de inclusão
    accDescr: A regra verificada determina se uma entidade entra ou não no cálculo.
    A[Entidade no recorte verificado] --> B{Satisfaz a regra comprovada?}
    B -->|Sim| C[Inclui no cálculo]
    B -->|Não| D[Não inclui no cálculo]
```

Para cada fluxo real, use rótulos curtos em português, orientação legível, caminhos identificados e a menor quantidade de nós necessária (ideal de 3–7, sem sacrificar exatidão). Mostre entrada, decisão, inclusão/exclusão e resultado quando materiais. Para estados de sucesso/erro, use um único fluxo de ciclo de vida compartilhado se ele explicar ambos; não repita ramificações já documentadas. Inclua cenários de não contagem, duplicidade ou falha apenas quando comprovados e úteis. Não desenhe transições não observadas como se fossem fatos. Diferencie transformação de dados de processo de negócio.

Valide sintaxe com Mermaid CLI ou ferramenta já aprovada; renderize e inspecione em Dark e Light, com `accTitle`, `accDescr` e equivalente textual. Não dependa de cor como único sinal. Evite fontes externas e links públicos. Se o renderizador não existir, use tabela de decisão ou texto verificável e registre a limitação; não declare renderização validada sem executá-la.

## 7. Viabilidade no QuickSight — estratégia e fallback

Confirme a versão, o tipo de folha, as propriedades nativas e o suporte para leitores antes de implementar. Use as referências oficiais ao final como ponto de partida, revalidando no ambiente real. Não confunda capacidades de uma página Markdown com as do dashboard.

| Prioridade | Solução | Condição de uso |
|---|---|---|
| 1 | Índice compacto e seletor por ID/grupo; detalhe no mesmo espaço | Parâmetros/controles e filtros locais ao catálogo, com conteúdo legível |
| 2 | Exibir/ocultar visuais por parâmetro (FAQ/detalhe sob demanda) | Layout free-form e regras condicionais suportadas; testar para leitor, sem lacunas ou sobreposição |
| 3 | Navegação da origem à folha Informações e seleção do ID | Ações nativas suportadas pelo visual, passagem do parâmetro testada, sem modificar o contexto operacional |
| 4 | Índice e blocos compactos agrupados, sem interação | Fallback universal quando interação não for viável; encontre pelo ID sem dependência externa |

A documentação AWS prevê regras condicionais em free-form para mostrar/ocultar visuais conforme parâmetros. Isso não comprova um acordeão nativo de FAQ com reflow automático. Teste o comportamento de texto, imagens, controles, posição, espaço em branco e mudança de seleção. Se uma seleção de detalhe funcionar melhor que múltiplos acordeões, prefira-a. Não implemente um controle meramente decorativo ou que faça alteração global no dashboard a cada clique.

Mermaid não deve ser tratado como renderizador nativo confirmado. Priorize tabela/caixa de texto nativa. Se o ambiente suportar imagens ou conteúdo visual customizado com origem autorizada, avalie exibição do diagrama renderizado com texto alternativo e compatibilidade de tema, sem depender de hospedagem pública. Caso contrário, mantenha Mermaid na documentação interna e apresente a versão concisa em texto/tabela no dashboard. Não crie portal, iframe externo, bucket público, serviço adicional ou conjunto de datasets duplicados só para simular um acordeão.

Se a melhor solução exigir um dataset de catálogo, primeiro avalie reutilizar a infraestrutura existente; se necessário, crie somente um catálogo de metadados autorizado, sem dados de clientes, com prefixo `cnabx_`, controle de acesso apropriado, escopo isolado e mecanismo de atualização versionado. Não crie um dataset por indicador.

## 8. Fonte única de verdade e automação sustentável

Adapte o catálogo à estrutura existente (JSON/YAML/Markdown ou modelo já adotado). Mantenha uma relação explícita entre ocorrências e regras canônicas. Não introduza formatos paralelos quando um existente atende. Exemplo JSON estrutural, não preenchido com regras reais:

```json
{
  "schema_version": 1,
  "next_sequence": 2,
  "occurrences": [
    {
      "display_id": "01",
      "occurrence_key": "example-sheet/example-visual/example-metric",
      "sheet_ref": "example-sheet",
      "visual_ref": "example-visual",
      "metric_ref": "example-metric",
      "rule_key": "example-rule",
      "label": "EXEMPLO — substituir após inventário",
      "lifecycle": "active"
    }
  ],
  "rules": [
    {
      "rule_key": "example-rule",
      "status": "bloqueado",
      "definition": null,
      "inclusion": null,
      "exclusion": null,
      "aggregation": null,
      "grain": null,
      "filters_and_time": null,
      "interpretation": null,
      "evidence": [],
      "diagram_ref": null,
      "tests": [],
      "blocker": "Exemplo estrutural: regra real ainda não investigada"
    }
  ]
}
```

O schema real deve suportar variantes por produto/contexto, versão da regra, alterações de rótulo, dependências, evidências, data de verificação, testes, referências a fluxos e IDs aposentados. Uma regra `validado` exige evidência e teste rastreável; não deixe placeholders na UI publicada como se fossem conteúdo real. Preserve registros bloqueados com indicação clara de limitação. Faça validação automática de schema, chaves únicas, IDs e referências, cobertura do inventário e ausência de referências órfãs.

Integre geração, validação, diff e sincronização ao CLI existente, sem scripts descartáveis, com idempotência e dry-run. Comandos conceituais, a adaptar ao contrato existente:

```sh
cnabx indicators inventory
cnabx indicators validate
cnabx indicators render-docs
cnabx indicators sync --dry-run
cnabx dashboard validate
```

Não declare que esses comandos já existem. Preserve configurações, autenticação, logs sanitizados, limites de consultas, paginação e rollback. Detecte mudanças de definição, filtro, SQL ou ID desde a última revisão e marque as regras afetadas para revalidação. Não renumere nem publique automaticamente descrições obsoletas. Reuse a mesma fonte de verdade para índice, detalhe, FAQ referenciado e documentação, reduzindo divergências.

## 9. Execução e validações obrigatórias

1. Capture baseline de definições, layout, inventário, filtros e amostras autorizadas; confirme escopo, acesso e estratégia de rollback.
2. Descubra todas as ocorrências, atribua IDs estáveis e reconcilie com o inventário visual. Registre exclusões justificadas.
3. Investigue a cadeia de evidências de cada regra. Valide a unidade, agregação, filtros, origem e interpretação. Classifique lacunas.
4. Prototipe a aba Informações usando componentes disponíveis e valide o tamanho/legibilidade do catálogo. Escolha interação nativa ou fallback por evidência, não por preferência abstrata.
5. Implemente IDs, catálogo, FAQ, fluxos úteis, documentação e automação no ambiente autorizado. Preserve a análise e o dashboard existentes. Não publique em produção sem autorização.
6. Execute os testes abaixo, corrija falhas, revalide e entregue evidências sanitizadas. Não encerre na primeira geração quando houver correção viável.

### Critérios de aceite verificáveis

- [ ] Cobertura: 100% das ocorrências documentáveis inventariadas têm ID e entrada correspondente; exclusões são justificadas. Nenhum ID duplicado, órfão ou sem classificação de evidência.
- [ ] Estabilidade: reordenação, mudança de tema, renomeação de rótulo e inclusão/aposentadoria de indicadores não alteram IDs existentes; segunda execução é idempotente.
- [ ] Fidelidade: cada regra declarada validada possui rastreabilidade até a definição e evidência de teste. Regras parciais/bloqueadas têm lacunas explícitas; não há descrição inventada.
- [ ] Reconciliação: valores antes/depois coincidem sob mesma versão, filtros, identidade, timezone e instante de carga; divergências explicadas, não mascaradas. A lógica dos indicadores não foi alterada.
- [ ] Casos-limite: para cada regra, execute os cenários materiais de inclusão, exclusão, nulo, zero/ausência, duplicidade, transição, reprocessamento, janela e erro; marque não aplicáveis com justificativa. Não force todos os cenários em regras simples.
- [ ] UI: IDs legíveis e discretos em todos os cards/subindicadores pertinentes, sem colisões com títulos, valores, menus ou controles; teste Dark/Light, zoom e resoluções representativas. Preserve fundos, cores e assinatura existentes; valide contraste WCAG AA (4,5:1 texto comum; 3:1 texto grande/contornos aplicáveis).
- [ ] Consulta: leitor localiza uma definição pelo ID ou nome com esforço mínimo; teste IDs de folhas diferentes, títulos repetidos, variantes por produto e estados vazios. Navegação/seleção não muda filtros operacionais indevidamente. Se houver FAQ/detalhe colapsável, teste abertura, fechamento, troca de seleção e layout real; fallback funciona quando interação não é suportada.
- [ ] Conteúdo: texto conciso, termos consistentes, nenhum parágrafo de SQL no painel, FAQs úteis e sem duplicação. Diagramas apenas quando agregam compreensão, regras/transições comprovadas, renderização validada quando usada e equivalente textual disponível.
- [ ] Segurança e desempenho: nenhuma exposição de dados restritos, alteração de permissões ou segurança de linha/coluna; teste com perfil leitor autorizado; compare desempenho/consultas com baseline, investigue regressões relevantes e respeite orçamento aprovado.
- [ ] Entrega: catálogo versionado, documentação, validações automatizadas, CLI reutilizável, diff revisado, rollback e evidências sanitizadas. Nenhuma duplicação desnecessária de dashboard, dataset ou infraestrutura.

### Relatório final exigido

Entregue uma síntese curta contendo: total de ocorrências inventariadas, numeradas e catalogadas; quantidade de regras canônicas e cobertura validada/parcial/bloqueada; exclusões justificadas; capacidades nativas comprovadas e fallback adotado; mudanças por artefato; resultados dos testes; regressões e correções; estado de cada critério; riscos e bloqueios remanescentes. Diferencie implementação em teste de publicação efetiva. Informe a ação necessária para concluir qualquer pendência. Não declare 100% concluído enquanto houver critérios obrigatórios não verificados.

## 10. Referências oficiais para revalidação

- AWS — DescribeAnalysisDefinition: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_DescribeAnalysisDefinition.html
- AWS — DescribeDashboardDefinition: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_DescribeDashboardDefinition.html
- AWS — DescribeDataSet: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_DescribeDataSet.html
- AWS — Athena SHOW CREATE VIEW: https://docs.aws.amazon.com/athena/latest/ug/show-create-view.html
- AWS — Conditional rules: https://docs.aws.amazon.com/quick/latest/userguide/conditional-rules.html
- AWS — Custom actions: https://docs.aws.amazon.com/quick/latest/userguide/custom-actions.html
- AWS — FreeFormLayoutElement: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_FreeFormLayoutElement.html
- AWS — SheetTextBox: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_SheetTextBox.html
- AWS — KPIVisual: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_KPIVisual.html
- AWS — Custom visual content: https://docs.aws.amazon.com/quick/latest/userguide/custom-visual-content.html
- Mermaid — acessibilidade: https://mermaid.js.org/config/accessibility.html
- W3C — WCAG 2.2: https://www.w3.org/TR/WCAG22/

**Execute agora:** descubra o estado real, avance nas etapas seguras e autorizadas, implemente a melhor solução nativa verificável, valide e corrija. O conteúdo deste prompt é uma especificação de trabalho, não uma fonte de regras de negócio.
