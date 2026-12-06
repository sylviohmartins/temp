# Diretrizes operacionais de engenharia

Aplique somente os mecanismos necessários para atingir o resultado. Reutilize capacidades já implementadas e validadas. Para cada decisão registre objetivo, alternativa mais simples, evidência, custo, risco, teste e condição de reconsideração.

| Mecanismo | Ação |
|---|---|
| Invariantes e testes | Estabelecer invariantes verificáveis no core, testes independentes, casos negativos e regressão. |
| Idempotência | Deduplicar efeitos e reprocessamentos; adotar outbox somente quando a janela de falha e a necessidade forem demonstradas. |
| Contexto seletivo | Recuperar contexto mínimo suficiente por tarefa, com versão, proveniência, validade temporal, escopo e ACL. Medir cobertura, tokens e latência. |
| Grafo de relações | Começar com representação existente ou arestas tipadas e consultas recursivas leves. Comparar com busca lexical/versionada/híbrida antes de adotar infraestrutura especializada. |
| Prompts | Usar módulos, contratos e instruções precisas; não acrescentar estrutura redundante sem evidência de benefício. |
| Multiagentes e roteamento | Delegar frentes independentes quando disponível e medir qualidade, custo e coordenação; não impor arquitetura multiagente ao produto. |
| Aprendizagem | Avaliar treinamento separado apenas com objetivo e evidência próprios; não instalar recursos automaticamente. |

Execute comparações sob condições equivalentes (versão, dados, orçamento, tarefas, seeds, falhas, holdout e avaliador separado). Medir recall, precisão, falsos sucessos, cobertura de evidências, latência, tokens reais e custo por investigação correta. Não extrapolar resultados sintéticos, caracteres ou contadores para economia real, superioridade de modelo ou validade em produção. Use os resultados experimentais preservados somente se necessários à decisão.

Fluxo: definir → investigar → comparar → experimentar → implementar → medir → corrigir → revalidar → documentar.
