# AI Mastery — aplicação ao SylvIN
Fonte: AI_Mastery(1).zip fornecido pelo solicitante, manifesto original 48/48 conferido. Relatório principal em documentos/AI_Mastery.md (capítulos 08–12, 16–25 e 27), resumo executivo, knowledge/protocolos_prompts.md, benchmarks/protocol.md, results/retrieval_summary.json, codex_pilot.json e validation_consolidation.json. Este arquivo é uma síntese seletiva; não reexecutar todos os experimentos históricos.
| Mecanismo | Evidência original | Decisão inicial para o produto |
|---|---|---|
| Invariantes/testes | 26/26 integrados; 2.400 jornadas sem violação observada | Reutilizar/adotar controles, validar no core e fixtures |
| Idempotência/outbox | 30/30 vs 8/30 sem proteção | Deduplicar efeitos/reprocessamentos; outbox só se necessidade demonstrada |
| Contexto seletivo | 2.290 vs 47.054 caracteres, 95,1% menos texto | Adotar recuperação por tarefa, medir tokens reais e cobertura |
| Grafo | 9/9 vs 6/9 critérios lexical; relacionamento B03 recall 1,0 grafo vs 0,3611 lexical versionado, n=24 | Pilotar grafo leve/arestas temporais, medir custo e recall; sem banco especializado por default |
| Filtro temporal/versões | Recuperação histórica e atual, remoção de resultados inválidos/stale nos conjuntos testados | Adotar proveniência, versão, validade, ACL |
| Prompt estruturado | 22/22 vs 22/22, +0,25% tokens de entrada; piloto pequeno | Evitar prompts redundantes, usar módulos e contratos |
| Multiagentes/skills/roteamento | Sem comparação causal no estudo | Delegar construção quando viável; produto só se ganho incremental |
| Learning-lab | Skill proposta, não instalada nem validada causalmente | Não instalar automaticamente; eventual treinamento separado |
O Codex teve 18 invocações, 14 inferências; quatro falhas antes de inferência. Quatro outputs em modo texto passaram 44 testes de replay; workspace bloqueado em piloto. Não extrapolar produtividade, custo financeiro, validade de produção, superioridade de modelo ou redução proporcional de tokens. Contexto integral acertou B05; o grafo preservou resposta sob orçamento. Medir baseline vs variante, tarefas/versões/orçamento equivalentes, seeds, falhas incluídas, holdout e avaliador separado. Fluxo: definir→investigar→questionar→experimentar→aplicar→medir→diagnosticar→corrigir→revalidar→consolidar→escalar. Fontes externas complementares: https://www.anthropic.com/research/effective-context-engineering-for-ai-agents ; https://www.anthropic.com/research/multi-agent-research-system ; https://www.anthropic.com/research/effective-harnesses-for-long-running-agents .
