# CNABX — Histórico de tarefas e Prompts Mestres

Cada Prompt Mestre corresponde a uma rodada independente de trabalho, normalmente uma sessão de melhorias. O próximo Mestre parte do estado real do projeto após as rodadas já executadas: não é uma versão cumulativa de todos os prompts anteriores.

| Mestre | Revisão | Tarefa | Estado informado | Arquivo |
|---|---|---|---|---|
| 01 | 1.4 | Identidade visual, branding e nomenclatura | Rodada anterior executada | [Mestre I](CNABX_PROMPT_MESTRE.md) |
| 02 | 2.2 | Catálogo de indicadores, Data Mesh, regras e evolução visual | Rodada anterior executada | [Mestre II](CNABX_PROMPT_CATALOGO_INDICADORES.md) |
| 03 | 1.9 | Divulgação persuasiva (uso e colaboração), autonomia, documentação, arquitetura, SQL, AI Playbook, aplicação do Impeccable e ajustes de delta/IDs | Nova tarefa incremental | [Mestre III](CNABX_PROMPT_DIVULGACAO_COLABORACAO.md) |

"Executada" indica o relato do solicitante, não comprovação de homologação de cada recurso. O estado efetivo será descoberto pelo agente no projeto.

## Política de evolução

- Durante uma mesma rodada ainda não executada, incorporar os complementos somente ao prompt daquela rodada.
- Depois da execução, congelar o prompt como registro histórico. Novas ideias e melhorias formam a próxima tarefa (04, 05 etc.), mesmo que incidam sobre componentes já tratados. Não alterar retroativamente Mestres anteriores.
- Uma retomada após intervalo prolongado de solicitações é um sinal forte de nova rodada, salvo indicação de que a tarefa anterior ainda está em andamento. Não exigir uma confirmação a cada retomada.
- Cada novo Mestre contém exclusivamente os novos requisitos e o contexto necessário para executá-los. Não juntar novamente as tarefas anteriores, nem exigir que o agente as reexecute. O projeto existente é o baseline.
- Quando um novo requisito incidir sobre algo já implementado, verificar, reaproveitar e alterar apenas o necessário. Se já estiver atendido, validar e preservar.
- Manter a numeração da rodada, a revisão dentro dela e o assunto descritivo. Os nomes atuais e URLs foram mantidos; a numeração oficial consta neste índice.
- Este repositório público armazena prompts genéricos, não documentação, queries, credenciais ou dados corporativos.

Para a terceira rodada, utilizar somente o Mestre III. As rodadas I e II não devem ser reexecutadas.
