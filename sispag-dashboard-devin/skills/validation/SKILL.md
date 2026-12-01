---
name: dashboard-adversarial-validation
description: Verificar critérios gerenciais, corretude de dados, QAS, segurança e design antes de declarar entrega.
---
# Gates de aceitação

Para cada gate registre PASS/FAIL/BLOCKED/NA, evidência, janela, responsável e correção. NA exige justificativa. P0 falho impede homologação. Não simule testes.

G0 — Baseline e segurança: ambiente QAS confirmado, snapshot/rollback, escrita autorizada, nenhum vazamento, teste de perfis/export.
G1 — Fontes: cada KPI publicado rastreável a fonte/coluna/SQL/grão, versão e confiança; validação de RIC por contrato; lacunas N/D. QAS identificado.
G2 — Reconciliação: totais independentes por arquivo/lote/instrução/pagamento; 1 instrução com segmentos complementares conta uma vez; 5 ocorrências não multiplicam pagamento; joins N:N sem fan-out; retry e duplicidade não inflacionam valores; remessa inválida não vira zero instruções conhecido; nulos/órfãos e estados desconhecidos visíveis.
G3 — Estados e tempo: cancelamento tecnicamente bem-sucedido não é liquidação; aceite parcial distinto; autorização/futuro não é falha; alteração de valor sem dupla soma; devolução tratada; data evento vs coorte vs snapshot; eventos tardios e fora de ordem; fuso, virada do dia, feriados/janelas; denominador zero N/D; períodos equivalentes; percentis e distinct não aditivos.
G4 — Retornos e consulta interna: retornos de inclusão e efetivação separados; geração não equivale transmissão externa, transmissão não equivale confirmação de recepção; RIC gerado não equivale disponível à central, e disponibilidade não equivale consulta. Esperado validado; obrigações 0:1/1:N/N:1 conforme contrato; atraso, regeneração/retransmissão, ausência de retorno/RIC, atraso de transmissão ou disponibilização, vínculo órfão; nenhum SLA sem prazo verificável. Teste retorno de inclusão transmitido com efetivação ainda futura e RIC indisponível sem inferir falha de transmissão externa. Teste RIC disponível e nunca consultado sem classificar como pendente.
G5 — UX: gerente responde perguntas essenciais sem manual; negócio encontra produto e resultado; central encontra caso e motivo; tecnologia localiza falha. Filtros e título coerentes, nenhuma sigla ambígua, percentuais com base, cores não únicas, dados vazios e longos legíveis.
G6 — Design: token/slide de origem, screenshot comparado, desvios documentados; se PPT indisponível, gate bloqueado e sem alegação de conformidade.
G7 — Performance: SQL real testado, bytes/duração dentro de limites autorizados, refresh/erros monitorados, filtros responsivos no QAS, sem meta inventada.
G8 — Entrega: assets versionados internamente, link/status QAS confirmado, documentação atualizada, lacunas/prioridades, instruções de continuidade. Compare antes/depois com evidências.

## Revisão adversarial
Para cada KPI procure contraexemplo que produza número errado porém plausível. Para cada visual pergunte: o leitor sabe o que representa, a unidade, data, denominador, ação e limitação? Pode confundir zero com ausência? O filtro altera universos incompatíveis? Dois públicos interpretam diferente? Simule com dados sintéticos isolados e reconcilie contra consultas independentes. Corrija, execute novamente e registre somente resultados reais. Não declare 100% de cobertura por existir uma lista de requisitos.

## Gates adicionais obrigatórios
G9: integração do Brain com prova de descoberta, configuração, carregamento, uso real, idempotência e não regressão (skill brain-integration).
G10: um único dashboard canônico por ambiente, todos os produtos via dimensão/filtro, abas, versão publicada e navegação verificadas (skill docs-lifecycle).
G11: documentação completa como código, manifesto/configuração validada, execução e tempos observados ou N/D, runbooks, onboarding de agente e segurança/links/build do portal quando permitido (skill docs-lifecycle). Não homologar se algum gate material estiver bloqueado.

G12 — CLI canônico: reuso/inventário, instalação e execução comprovadas, comandos recorrentes QAS testados quando autorizados, segurança/credenciais, dry-run, idempotência, saída compacta, documentação, cache/freshness, falhas, rollback e continuidade. Verifique que agentes usam o comando existente em vez de regenerar scripts. Gate conforme cli-engineering; não aceite stubs como entrega.
