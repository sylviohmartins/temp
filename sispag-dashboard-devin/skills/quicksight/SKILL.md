---
name: quicksight-qas-delivery
description: Evoluir assets QuickSight QAS com reversibilidade, filtros consistentes, governança e desempenho.
---
# Implementação QAS

1. Confirme conta/region, identidade, namespace, assets existentes, permissões e dataset source; inspecione a análise e dashboard atuais. Use APIs/CLI oficiais disponíveis ou UI autorizada. Consulte documentação da versão instalada, não assuma suporte. Capture snapshot/export de dependências quando permitido (DescribeAnalysisDefinition/DescribeDashboardDefinition, asset bundle). Não exporte assets corporativos para repo público.
2. Escolha menor alteração de valor; copie análise ou versione de modo reversível. Preserve IDs e visuais úteis quando possível; não sobrescreva alterações concorrentes. Documente diferenças e rollback. Use fonte e datasets QAS autorizados, sem modificar ACLs nem conectar produção.
3. Datasets com granularidade compatível; configure SPICE/Direct Query conforme frescor, custo, volume e SLA real. Planeje refresh, falhas de ingestão, janela retrospectiva de dados tardios; exiba freshness da fonte e dataset. Não afirme tempo real sem evidência.
4. Defina parâmetros/filtros e escopo por aba; período e referência temporal explícitos. Filtros cross-dataset só se semântica compatível. Quando filtro não se aplicar ao KPI, indique. Teste seleção única/múltipla, todos, vazio, datas, produto misto, mudança de aba, drill e reset. A central deve poder pesquisar identificadores autorizados e ver linha do tempo, causa, etapa e orientação de atendimento; não inferir transmissão de mera geração, recepção de mera transmissão, nem consulta efetiva de mera disponibilidade do RIC. Separe retornos externos de inclusão e efetivação da consulta interna da central. Teste filtros e rastreamento dos três fluxos.
5. Nomes gerenciais PT-BR, descrições/tooltip com fórmula e base, número e unidade; comparação coerente. Atribua cada visual a uma pergunta e ação. Para valores monetários, use formatos BR e preserve precisão no dado.
6. Segurança: least privilege; RLS/CLS quando requerido, teste perfil autorizado e não autorizado, exports/compartilhamento restritos, dados pessoais minimizados. Não conceda acesso novo sem aprovação.
7. Versione definições, SQL, mapeamentos de dataset, configuração de tema e inventário em repo corporativo autorizado. Parametrize IDs específicos; não publique segredos. Valide JSON/API, status de criação/atualização, erros de ingestão, renderização real, tempo de resposta e consumo. Publique versão QAS apenas se autorizado; retorne link interno e status verificado.

Saída: análise/dashboard executável em QAS, diferenças vs baseline, dataset e refresh, testes de interação, versão e rollback. Se não houver acesso, preserve artefatos e descreva bloqueio, não declare publicação.


## Inventário obrigatório de recursos nativos do QS (capability-driven)
Antes de desenhar ou alterar visuais, determine edição/assinatura, região, permissões de autor, recursos liberados pelo administrador, limites efetivos, versão da API/SDK/CLI e capacidades acessíveis via console. Não confunda recursos documentados pela AWS com recursos habilitados no QAS. Registre uma matriz: recurso | disponível/testado | uso proposto | evidência | restrição | alternativa | decisão. Revalide divergências entre API e console. Priorize recursos nativos que entregam valor; não habilite recursos pagos, IA, compartilhamento ou novos acessos sem autorização.

- Visuais: KPI com comparação temporal e meta aprovada, linhas (tendência), barras empilhadas 100% (estados exclusivos), barras horizontais (ranking), tabelas e pivot com formatação condicional, heatmap (dia/hora), histograma (tamanho/latência), combo/Pareto quando viável. Avalie small multiples, gráficos de funil apenas para coorte cumulativa consistente, Sankey apenas se transições verificadas. Use alternativas nativas caso não suportado; evite custom visual externo e excesso de gráficos. Não escolha recurso só porque existe.
- Layout e design: tema próprio, fontes e estilos suportados, grid/tiled vs free-form, textos, títulos e subtítulos dinâmicos quando disponíveis, bordas, espaçamentos, cores categóricas e semânticas, dimensionamento e responsividade. Compare renderização com PPT; verifique estados vazio/erro e legibilidade em resolução alvo. Não use HTML/CSS arbitrário ou fontes não suportadas como se fossem nativos.
- Interação: parâmetros, controles de filtro, seleção múltipla, filtros relativos, controles dependentes/cascading, defaults, escopo de filtros por visual/aba/dataset; ações de filtro/navegação, drill-down e tooltips (inclusive sheet tooltip se suportado), pesquisa por identificador autorizado, reset e bookmarks quando habilitados. Teste passagem de contexto remessa → lote → instrução → retorno de inclusão/efetivação → RIC interno. Valide se filtros não relacionados não alteram KPIs indevidamente. RLS/CLS continuam sendo controles de segurança; parâmetro/filtro não substitui autorização.
- Cálculos: calculated fields, distinct_count, agregações condicionais, comparação período anterior, running totals, percentis e LAC-A/LAC-W quando necessários. Estude order of evaluation, PRE_FILTER/PRE_AGG/POST_AGG_FILTER, contexto de filtros e total/subtotal. Centralize semântica no Athena quando compartilhada ou complexa; mantenha apenas cálculos de apresentação no QS se suficiente. Teste cada resultado contra SQL independente, inclusive denominador zero, totais não aditivos, fan-out, filtros e coortes.
- Operação: SPICE ou Direct Query conforme evidência; ingestões e refresh incremental/full, limites de capacidade e custo, atualização tardia, monitoramento de ingestão, freshness e falha. Reutilize dataset, defina grão e segurança. Avalie filtros cross-dataset apenas quando compatíveis.
- Recursos avançados (opcionais, sujeitos à disponibilidade): alertas de limiar, insights/anomalias, forecasting, assinaturas/relatórios agendados, bookmarks, exportação, narrativas e Q/GenBI. Para cada candidato, comprove caso de negócio, dados suficientes, precisão, destinatários autorizados, custo, privacidade, licenciamento e disponibilidade. Não envie notificações, dados ou relatórios para terceiros sem autorização. Não confunda anomalia com incidente ou previsão com fato; não use IA para expor dados sensíveis. Se desabilitado, documente alternativa nativa ou Athena/observabilidade autorizada.
- Entrega e manutenção: valide suporte a Describe/Create/Update Analysis/DashboardDefinition, temas, export/import de asset bundles, versionamento/rollback e status real de publicação. Não presuma que a API cobre todas as funções do console. Teste recursos efetivamente renderizados e ações com perfis reais autorizados. Registre por visual recurso, dataset, campos, cálculo, ação, filtros, origem de token, evidência e fallback.

### Referências oficiais (consultar versões atuais)
- Tipos de visual: https://docs.aws.amazon.com/quick/latest/userguide/working-with-visual-types.html
- Abas interativas: https://docs.aws.amazon.com/quick/latest/userguide/working-with-interactive-sheets.html
- Ações: https://docs.aws.amazon.com/quick/latest/userguide/quicksight-actions.html
- Parâmetros: https://docs.aws.amazon.com/quick/latest/userguide/parameters-in-quicksight.html
- Controles: https://docs.aws.amazon.com/quick/latest/userguide/filter-controls.html
- Drill-down: https://docs.aws.amazon.com/quick/latest/userguide/adding-drill-downs.html
- LAC: https://docs.aws.amazon.com/quick/latest/userguide/level-aware-calculations.html
- Ordem dos cálculos: https://docs.aws.amazon.com/quick/latest/userguide/order-of-evaluation-quicksight.html
- Temas: https://docs.aws.amazon.com/quick/latest/userguide/themes-in-quicksight.html
- Limites: https://docs.aws.amazon.com/quick/latest/userguide/analysis-item-limits.html

Não fixe quotas sem validação da documentação e da conta QAS. O resultado esperado é um painel nativo, interativo, eficiente e sustentado por evidências, não uma reprodução estática do PPT.

## Regra de publicação única
Um dashboard canônico publicado por ambiente. Produtos são dimensões/controles; organize abas por perguntas, não crie dashboards por produto/público. Confirme versão publicada, não apenas versão criada. Reaproveite a análise, IDs, datasets e filtros. Use versões reversíveis ou análise de teste sem criar dashboards consumidores adicionais. Teste contagem de publicações e navegação. Consulte a skill docs-lifecycle.
