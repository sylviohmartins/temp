# Templates de conhecimento persistente (preencher somente no ambiente corporativo autorizado)

Use estes modelos no repositório corporativo aprovado; este repo público deve permanecer genérico. Nenhum exemplo real deve ser copiado para cá.

## discovery/source-catalog.csv
source_id,logical_entity,source_reference,owner,grain,primary_key,partition,layout_version,event_time,ingestion_time,update_frequency,retention,classification,evidence_ref,confidence,last_verified

## discovery/relationships.csv
left_source,right_source,join_keys,expected_cardinality,observed_cardinality,orphans,duplicates,window,evidence_ref,confidence,decision

## metrics/catalog.csv
metric_id,display_name,question,audience,priority,grain,source_ids,numerator,denominator,sql_ref,date_basis,as_of,filters,exclusions,null_policy,aggregation,unit,refresh,target_source,owner,availability,evidence_ref,test_id,last_verified

## design/tokens.csv
token,category,value,ppt_version,slide_or_master,usage,quicksight_mapping,deviation,status,evidence_ref

## dashboard/visual-inventory.csv
sheet,visual_id,title,question,metric_ids,dimensions,date_basis,filters,action,priority,baseline_status,validation_ref

## validation/test-results.csv
test_id,gate,scenario,expected,actual,status,evidence_ref,window,executed_at,correction,retest_ref

## decisions/ADR-000-template.md
- Contexto / alternativas / evidência
- Decisão / motivo / trade-offs
- Impacto / risco / rollback
- Owner / data / condição de revisão

## gaps/backlog.csv
gap_id,description,impact,audience,priority,missing_dependency,next_action,owner,status

## Checkpoint de sessão
Objetivo; baseline; fontes e hipóteses consultadas; achados confirmados; inferências; mudanças efetuadas; evidências; gates; falhas corrigidas; bloqueios; próxima ação. Não registrar raciocínio privado, apenas decisões e evidências verificáveis.

## Estrutura interna sugerida
discovery/, metrics/, design/, sql/, datasets/, dashboard/, validation/, decisions/, gaps/, changelog/. Adapte à estrutura existente, não duplique registros. Versione definições e scripts de forma parametrizada, sem segredos; evidências sensíveis ficam em armazenamento autorizado e referenciadas por ID interno.

## Matriz pergunta → ação (exemplos)
- Gerência: quais produtos desviaram do padrão? Comparação por produto e período; ação investigar desvio.
- Negócio: pagamentos elegíveis efetivados no prazo? Coorte e calendário; ação avaliar causas.
- Central: o retorno de inclusão/efetivação foi transmitido à empresa? O RIC está disponível, atualizado e suficiente para consulta interna? Linha do tempo, obrigação, status de transmissão e consulta; ação conforme orientação aprovada.
- Operações: quais pendências vencidas exigem atuação? Fila e idade; ação priorizar.
- Tecnologia: qual etapa tem falha ou degradação? Telemetria e percentis; ação investigar.
- Risco: existem divergências ou duplicidades? Reconciliação; ação investigar e escalar.

## brain/integration.csv
proposed_capability,canonical_skill_ref,decision,reason,registry_ref,dependencies,configured_version,load_evidence,exercise_evidence,regression_evidence,idempotency_evidence,status

## operation/execution.csv
job_id,purpose,trigger,schedule,timezone,window,dependencies,timeout,retry_policy,concurrency,cost_limit,observed_duration,refresh_mode,freshness,owner,evidence_ref,last_verified

## docs/catalog.csv
page_id,title,canonical_source,owner,related_metric_ids,related_asset_refs,classification,version,last_verified,build_status

## Handoff obrigatório
Manifesto e entrypoint canônicos, versão do dashboard publicado, evidências G0–G11, mapa de skills canônicas, comandos validados, dependências, pendências e próxima ação. Nunca copiar segredos ou conteúdo interno para a origem pública.

## automation/commands.csv
capability_id,canonical_command,version,input_schema_ref,output_schema_ref,read_write,auth_scope,environment,idempotency,timeout,retry_policy,cache_policy,owner,test_ref,last_verified,status

## automation/executions.csv
operation_id,command_ref,environment,started_at,duration,status,correlation_ref,scan_bytes,cost_estimate,evidence_ref,checkpoint_ref

Handoff: inclua CLI instalada, versão, help/doctor, inventário de comandos e G12. Outputs detalhados somente sob demanda em armazenamento autorizado.
