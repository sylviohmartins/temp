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
