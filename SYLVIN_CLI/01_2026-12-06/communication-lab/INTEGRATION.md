# Comunicação — contrato de integração
## Fluxo
1. O CLI investiga e produz fatos versionados, diagnóstico e evidências autorizadas. Não carrega a skill de comunicação.
2. O coordenador seleciona a audiência, template e fatos permitidos; minimiza o contexto e mantém o diagnóstico imutável.
3. Em redação/revisão explícita, resolve agent/SKILLS.json e a skill canônica. Divulgação e adoção podem usar benefício concreto e ação proporcional. Incidentes, handoffs e avisos usam modo neutro.
4. O script literal opcional valida termos, números/URLs prescritos, tamanho e estilo conforme contrato. Limitações semânticas continuam; a revisão de sentido, segurança, audiência, autorização e formulário é independente.
5. Rascunho permanece rascunho. Somente o fluxo existente pode aprovar, enviar, fechar ou reatribuir. O resultado da redação não modifica o case nem suas evidências.

## Coexistência
- Skills de Go/CLI/teste/review e fluxo de entrega: responsabilidade de engenharia; sem alterações no código ou nos contratos existentes.
- Untangle: refatoração proporcional; Impeccable: interface. Não carregar as três skills em toda tarefa.
- Comunicação: etapa final, metadados de descoberta, SKILL.md conciso, zero a duas referências normalmente; exemplos filtrados, laboratório fora da skill. Sem dependência obrigatória nova para o core, sem serviço paralelo e sem ação de envio.
- Reconciliar nome/versão/hash no Brain. Se existir equivalente, testar e adaptar sem duplicar. Instalar em um projeto autorizado por vez. Runtime nativo não confirmado; fallback documentado não equivale a invocação.
- Os 20 casos de ativação e 10 adversariais são entradas de teste de agente, não resultados de ativação real. A estrutura, políticas e scripts foram avaliados localmente. O gate semântico não é implementado por regex; exigir avaliação independente/humana das alegações e polaridade. Sem LLM, não alegar melhoria de persuasão, conversão ou tokens.
- Preservar licença e registros técnicos sob demanda. As referências principais de formato, contagem ponderada e estudos de linguagem concreta, framing e frameworks foram conferidas; não foi realizada revisão integral de todos os links ou validação causal do método.

## Fechamento
R24.3: integração e regressão do candidato; R38.3: runtime real ou fallback efetivamente usado, revisão semântica, audiência e nenhuma alteração de diagnóstico/aprovação. Os 133 mínimos originais permanecem, com dois adicionais de escopo já existente. Não reexecutar rodadas históricas. O escopo da mudança é a comunicação; não refatorar o núcleo do CLI.
