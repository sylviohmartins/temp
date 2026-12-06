# 05 — Validação

Comprove a correção da entrega antes de submetê-la à revisão e identifique os resultados efetivos da CI/CD.

## Durante a implementação

Associe critérios de aceite a cenários verificáveis e execute verificações seletivas enquanto evolui a solução. Trate achados conforme [issues.md](issues.md). Resultados incrementais não substituem os gates exigidos para submissão.

## Validação local antes do commit

1. Relacione os critérios de aceite às verificações e selecione as tarefas vigentes do projeto. Consulte as skills técnicas, README, AGENTS.md e configurações de qualidade.
2. Confirme a base Git do delta nas verificações que dependem dela; uma referência inválida não autoriza aprovação vazia. Inclua arquivos novos e execute verificações globais conforme o contrato do projeto. Antes da submissão, valide também a governança do par real origem/destino com o validador executável da CI, não apenas a matriz genérica de cenários. No Dex, `mise run ci quality:ci`, sem argumentos adicionais, simula a MR quando o destino está registrado no Git local. Confirme as proteções reais separadamente no GitLab. Execute verificações proporcionais ao escopo: formatação, análise estática, testes, cobertura, build, segurança, contratos e documentação quando aplicáveis. Respeite os gates e metas do projeto; evite duplicar verificações já abrangidas por uma tarefa equivalente. Para alterações exclusivamente documentais, valide estrutura, referências e coerência, sem executar toda a suíte por padrão.
3. Realize revisão técnica do diff completo, incluindo arquivos novos e gerados, com a skill de code review adotada pelo projeto quando aplicável. Verifique correção, regressões, arquitetura, compatibilidade, testes, segredos, dados privados, artefatos indevidos e mudanças fora do escopo. Resolva achados bloqueantes e revalide; revisão técnica não equivale à aprovação da MR.
4. Corrija falhas relacionadas à entrega e repita as verificações afetadas. Não enfraqueça testes, reduza metas, desabilite gates ou altere a CI para obter aprovação artificial.
5. Registre evidências: comando ou job, resultado, revisão ou conteúdo local validado, escopo, métricas pertinentes e referência ao relatório. Diferencie sucesso, falha, pendência, não aplicável (com justificativa) e não executado. Não marque como aprovado o que não foi verificado. Preserve denominadores de cobertura e mutação e investigue desvios das metas; não confunda metas com thresholds automatizados.

## Tratamento de resultados

| Situação | Ação |
| --- | --- |
| Regressão da entrega | Corrigir e repetir as verificações afetadas. |
| Problema preexistente | Aplicar o encaminhamento de [issues.md](issues.md). |
| Falha de infraestrutura | Diagnosticar, preservar código e reexecutar quando autorizado. |
| Limitação da ferramenta | Registrar evidência ausente e buscar alternativa autorizada equivalente. |
| Falha obrigatória não resolvida | Interromper o avanço. |
| Verificação opcional com falha | Investigar impacto real; bloquear se revelar risco impeditivo ou violação do aceite. |

## Validação remota

Use esta seção na MR, pós-merge e release.

- Consulte a configuração CI/CD da revisão relevante, incluindo regras, dependências, variáveis conhecidas e gates obrigatórios. Identifique evento, ref, SHA e pipeline correspondente.
- Verifique jobs selecionados, últimas tentativas de cada job, estados, relatórios e artefatos necessários. Diferencie jobs obrigatórios, opcionais, manuais, ignorados e não selecionados. Um pipeline verde não comprova execução de todos os jobs nem publicação; uma tentativa antiga com falha não invalida uma reexecução aprovada da mesma revisão.
- Se a pipeline não for criada, confirme se as regras explicam a ausência; não invente aprovação. Se um gate esperado não executou, trate como pendência.
- Em falha, investigue a causa e o impacto. Corrija apenas dentro do escopo autorizado. Reexecuções, cancelamentos ou acionamento de jobs manuais exigem autorização compatível; nunca acione publicação como simples retry.
- Após novos commits, mudança de destino da MR ou sincronização da base, valide o SHA e o contexto atualizados. Não use evidências de revisão anterior como aprovação da atual. Se a execução estiver pendente ou a ferramenta não permitir consulta, informe o estado e a ação necessária.

## Validação funcional (QA)

Para mudanças observáveis, siga [qa.md](qa.md): derive casos do aceite, execute-os na revisão pertinente e registre evidências. Quando a execução depender do responsável, apresente checklist com comandos copiáveis e informe o estado real da pipeline. Registre resultados na MR conforme [merge-requests.md](merge-requests.md).

## Validação da entrega e promoção

Antes de submeter ou atualizar uma promoção, valide localmente o delta acumulado da milestone ou release contra a referência remota atualizada do destino efetivo, utilizando a mesma base do MR para as verificações incrementais. Na integração, verifique o conjunto e não somente os resultados individuais das issues: aceite funcional, compatibilidade, regressões, documentação, build, segurança, cobertura e mutação conforme a política. Valide a pipeline de promoção e a pós-merge no destino correto; não reduza gates para acomodar um delta maior. Se um job incremental não comportar o escopo, utilize a estratégia autorizada de validação ampla e registre resultados e limitações. A publicação permanece um gate separado.

## Critérios de conclusão local

- [ ] Critérios de aceite demonstrados e diff completo revisado, incluindo legibilidade, ordem das declarações, espaçamento, separação dos cenários BDD e adequação editorial ao propósito da documentação, conforme as convenções do projeto.
- [ ] Gates locais aplicáveis satisfeitos; achados bloqueantes resolvidos.
- [ ] Evidências, métricas, resultados opcionais e limitações registrados sem segredos.

## Critérios de conclusão remota

- [ ] Evento, ref, SHA e pipeline pertinentes confirmados.
- [ ] Gates remotos obrigatórios satisfeitos na revisão correspondente ou ausência de pipeline esperada justificada pelas regras vigentes.
- [ ] Resultados opcionais, artefatos e limitações avaliados; nenhuma pendência impeditiva.

## Continuidade

Com validação local concluída, consulte [merge-requests.md](merge-requests.md). Para CI pós-merge ou release, retorne à referência da etapa de origem. Uma falha obrigatória impede avanço para revisão final, integração ou publicação, conforme a etapa.

## Fontes oficiais

- [Pipelines](https://docs.gitlab.com/ci/pipelines/)
- [Regras de jobs](https://docs.gitlab.com/ci/jobs/job_rules/)
- [Controle de jobs](https://docs.gitlab.com/ci/jobs/job_control/)
- [Artefatos](https://docs.gitlab.com/ci/jobs/job_artifacts/)
