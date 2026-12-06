# SylvIN — Qualification Lab v1.7

Este é um recorte experimental compilado sobre a base única. O patch não é uma segunda base de produto, nem a implementação integral do SylvIN. A identidade interna do candidato ainda exige migração; comandos, contratos do Brain, provedores e UI finais devem ser adaptados no repo autorizado. Não copie código experimental sem revisão.

## Reprodução
Em Linux/WSL com Git, Go 1.27.4, Python 3 e dependências Go verificadas/cached, em diretório novo privado e com espaço temporário superior a 5 GiB:
~~~sh
bash qualification-lab/reproduce.sh /caminho/novo-workspace
~~~
O script copia o snapshot, aplica o patch em cópia separada, compila, executa todos os testes Go, vet e o avaliador com duas sementes. Não altera upstream nem instala toolchain. A configuração experimental é JSON estrita, não o YAML v5 final. O coletor HTTP só admite loopback e GET; arquivos confinados via os.Root; não é cliente Datadog/ServiceNow. Candidato retorna JSON, não persiste dossiê completo nem integra protocolo/worker. Não use em produção. Os dados das jornadas são gerados após hash do binário; as sementes são independentes em dados, mas o avaliador e as classes são conhecidos, portanto NÃO constituem avaliação cega independente.

## Resultados
- Primeira rodada: 408/411 checks; erro após terminal foi classificado RECOVERED indevidamente nos três ambientes.
- Correção: erro simultâneo ou posterior ao último terminal gera INCONCLUSIVE; novo terminal posterior a erro pode recuperar somente com estado final compatível. JSON duplicado, mapeamentos ambíguos e semântica ausente são rejeitados. A regra temporal vale apenas para relógio e vocabulário sintéticos; o produto precisa provar causalidade, não inferir de horário.
- Reorganização conforme AGENTS.md da base: namespace e comando separados de internal/features/incident/investigate, reutilizando kit/Cobra/auditoria. Não mudar infraestrutura existente só para satisfazer o lab.
- Patch reaplicado em nova cópia limpa. 58 pacotes Go com testes passaram, seis sem testes, vet aprovado. Dois conjuntos de 62 jornadas, 513 verificações cada (1.026 verificações); 124 classificações esperadas. Os tempos de subprocesso são observações locais e incluem inicialização/auditoria/Git, não SLO ou benchmark comparativo.
- Cinco suítes anteriores reexecutadas no WSL: async, collaboration, protocol, enterprise, decisions. Três suítes de referência reexecutadas em container separado: 41 extração/ITSM, 42 UI e 16 perfis. Veja evidence/.
- Nenhuma conexão corporativa, operação remota mutante ou chamada LLM. O relatório COVERAGE.md registra os 66 IDs sem fechar o produto.

## Método e próximos passos
Leia candidate.patch como evidência e proposta de recorte, não como código final obrigatório. Descubra Brain real antes de adaptar. Compare implementação existente com esse contrato; reaproveite somente o que satisfizer critérios. Execute o CLI candidato real contra o avaliador; não use wrapper com lógica de diagnóstico ou gabarito. Faça variantes independentes fora do contexto do agente (novas estruturas, vocabularios, estados, relações, relógios, políticas, versões e contratos; não apenas nomes aleatórios). Para API/browser, capture chamadas, respostas e efeitos com um avaliador independente; compare conteúdo, cobertura, hashes e ausência de escrita, não apenas contadores retornados. Prove cada alegação por evidências preservadas; hashes do candidato sozinhos não substituem bytes originais. Inclua limites de token, concorrência, injeção de falhas e restauração em sandbox. Reexecute fluxos afetados e regressões após integração real.

Untangle: metodologia manual baseada no SKILL.md consultado na análise experimental; não houve invocação nativa nem subagentes reais disponíveis. Aprendizado: a regra temporal era dependência implícita e a capacidade compartilhável estava em camada legada; a correção tornou ordem de eventos explícita e deslocou a lógica ao feature, preservando testes. Nenhuma refatoração ampla ou remoção de testes. A aplicação nativa e revisão independente continuam exigidas quando o runtime permitir. Impeccable não foi executado; não houve mudança da UI aprovada.
