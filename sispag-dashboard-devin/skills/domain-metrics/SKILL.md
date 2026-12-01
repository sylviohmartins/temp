---
name: cnab-ric-business-metrics
description: Definir indicadores gerenciais de pagamentos por arquivo e comunicação ao cliente, sem dupla contagem nem ambiguidade.
---
# Semântica e catálogo de candidatos

Hierarquia: remessa física/lógica → lote → instrução de negócio → pagamento, segmentos físicos e eventos são outras granularidades. Inclusão, alteração e cancelamento são instruções, não três pagamentos. Relacione pagamentos sem supor identificador universal. Classifique produto, tipo, forma, movimento, versão, canal, empresa, contrato, situação e ocorrência; derive taxonomia exclusiva onde necessária. Valide catálogo interno e significado do RIC; não invente expansão da sigla ou cardinalidade.

Quatro eixos independentes: processamento técnico; decisão de aceite/rejeição; estado financeiro; comunicação. Distinga autorização pendente, agendamento futuro, execução, rejeição, cancelamento, devolução, desconhecido. Ocorrência pode ser positiva/informativa; múltiplas ocorrências não multiplicam entidades ou valores.

## Inventário mínimo a avaliar (não é lista obrigatória de gráficos)
- Entrada: tentativas recebidas, remessas únicas, identificadas e não interpretáveis, lotes/instruções identificados, empresas com remessas, tendência horária/diária/mensal, produto/canal/layout, distribuição de tamanho, concentração, duplicidade.
- Resultado CNAB: aceite integral/parcial, rejeição, em processamento, falha técnica, desconhecido; denominador e cobertura da decisão; estados de lote e instrução; inclusão/alteração/cancelamento separados; resposta do produto, reprocessamentos e retries; pendências e vencidas.
- Financeiro: solicitações de inclusão únicas, valor original e atualizado, agendado, aguardando autorização, efetivado bruto, devolvido, líquido se reconciliável, rejeitado/cancelado, vencimento hoje/futuro, valor em risco (não prejuízo), ticket médio. Use fonte financeira autorizada e moeda; não some valores de movimentos nem registros complementares. Diferencie fluxo de liquidação na data e estado atual da coorte.
- RIC e retorno (separados): obrigação esperada por regra comprovada, artefato gerado, disponibilizado, confirmado/consultado apenas se observável, pendente, vencido, falha de geração e entrega, regeneração, duplicidade, correlação, cobertura de registros, tempo de geração/disponibilização, cumprimento de prazo e empresas impactadas. Não calcule esperados por simples contagem de remessas sem contrato. Sem obrigação observável, use cobertura dos vínculos disponíveis e marque SLA não calculável.
- Causas e atendimento: motivos de rejeição por código/contexto/versão, frequência e entidades distintas afetadas, impacto por empresa/produto, recorrência, orientação aprovada, fila priorizada e consulta de remessa/lote/instrução/arquivo resposta. Chamados apenas se fonte integrada.
- Confiabilidade: taxa de falha técnica, falhas transitórias e finais, idade de pendência, volume por intervalo, percentis P50/P95/P99, etapas, SLA por produto, atraso RIC/retorno, conciliação de totais, órfãos, duplicidades, registros esperados ausentes, freshness e cobertura analítica. Disponibilidade real apenas com telemetria/SLO.
- Descubra candidatos adicionais, compare impacto e acionabilidade com baseline. Não crie indicador sem pergunta/decisão.

## Contratos e nomes
Use entidade + situação + unidade/tempo quando necessário. Ex.: Remessas recebidas; Remessas integralmente aceitas (% das decisões concluídas); Instruções com falha técnica final; RICs disponibilizados no prazo (% das obrigações elegíveis); Empresas impactadas por atrasos; Valor dos pagamentos efetivados (R$). Não use OK, sucesso genérico, erros sem categoria, volume financeiro ambíguo, cliente ativo sem definição.
Taxas: soma numeradores / soma denominadores, zero denominador = N/D; indique base, exclusões e desconhecidos. Aceite integral + parcial + rejeição somam decisões quando estados exclusivos. Falhas finais e transitórias distintas. Para SLA, universo com prazo atingido na data de corte; inclua pendentes vencidos, não penalize pagamentos futuros; respeite calendários e janela contratual. Comparação de taxas em pontos percentuais e períodos equivalentes.
Mostre impacto distinto por empresa na união dos motivos, não soma. Para status atual use as-of; para eventos use data do evento. Não confunda coorte e fluxo. Defina regras de agregação, unidades, moeda, fuso e atualização.

Saída: catálogo versionado e validado, prioridades P0/P1/P2, status de viabilidade, critérios de aceitação e exemplos sintéticos.
