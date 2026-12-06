# Avaliação técnica sob demanda

Insumo experimental v0.1.0: SHA-256 257f781dacbc49cb4128f594fca88708aa5251fb8b047e170d715580f600d809. 48/48 hashes do manifesto e CRC conferidos; 15/15 testes originais reexecutados em Git bare/clones locais (Python 3.13.5, Git 2.47.3, 13,328 s). Quatro casos negativos reais adicionais foram aceitos indevidamente: done com apenas exit_code=0, path ../../outside no estado, JSON com chave duplicada, sync de commit não revisado. A skill integrada adapta os procedimentos e acrescenta contrato/testes de referência; não promove o Python original a produto. Instalação no runtime, autenticação, secret scanning, efeito/lease/ACL, CI e avaliação semântica independentes são pendências. Não há licença explícita no ZIP; não copiar o código original como dependência. Os registros de benchmark abaixo são resultados declarados no pacote, não reexecução do benchmark nesta rodada.

| Política | Recuperação | Reexecuções | Mediana total |
|---|---:|---:|---:|
| Git ao final | 0/3 | 3 | 7.919 ms |
| Continuidade estruturada | 3/3 | 0 | 26.832 ms |
| Git incremental manual | 3/3 | 0 | 7.648 ms |

Nove aceites finais em Java 21, Python CLI e SQLite, uma execução por combinação; estado 503–507 bytes. Não houve teste real de dois agentes autenticados, esgotamento de créditos, tokens/custos ou GitHub hospedado. O overhead não justifica aplicar a skill a toda tarefa; piloto em mudanças longas e handoffs. Não duplicar mission-control, protocolo, memória, worker ou store. Referências verificadas: https://git-scm.com/docs/git-push e https://developers.openai.com/cookbook/articles/codex_exec_plans. Sem pesquisa de origem como tarefa operacional.
