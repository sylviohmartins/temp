---
name: brain-integration-and-agent-runtime
description: Integrar capacidades ao Sylvins Brain sem duplicação, validar instalação e consumo real por agentes.
---
# Integração inteligente ao Sylvins Brain
A pasta anexada é uma proposta de capacidades, não um pacote para copiar indiscriminadamente. Localize o checkout/repositório Sylvins Brain já autorizado na sessão; confirme identidade, remoto, branch, classificação, acesso e escopo de escrita. Se não localizado, registre bloqueio, não invente URL nem crie repositório substituto. Não transfira materiais internos ao repo público de origem.

## Descobrir antes de modificar
- Leia README, AGENTS.md/instruções de escopo, convenções, árvore, manifests, registries de skills, config, scripts de bootstrap, hooks, CI, documentação, dependências, versões, ADRs, regras de segurança e integrações existentes. Inspecione mecanismos reais de Devin (setup, knowledge, playbooks, skills ou equivalentes) disponíveis nesta organização; não presuma que um arquivo SKILL.md é automaticamente carregado.
- Catalogue skills existentes e propostas por objetivo, gatilho, escopo, inputs/outputs, dependências, precedência, consumidor e proprietário. Identifique conflitos, sobreposição e lacunas. Produza matriz REUSE/EXTEND/MERGE/ADD/REJECT com motivo, caminho canônico, compatibilidade e teste; nenhuma duplicação só para manter nomes do ZIP.
- Reutilize o mecanismo nativo existente, adapte frontmatter, schemas, naming, paths e referências; mantenha capabilities genéricas independentes do projeto. Regras internas específicas de SISPAG ficam no projeto autorizado, não em skills globais, salvo justificativa. Use composição/referências a conteúdo canônico em vez de múltiplas cópias. Não sobrescreva instruções de nível superior nem desative controles para fazer funcionar.
- Valide dependências e versões; use gerenciador/lockfile vigente, pin quando adequado, least privilege, análise de origem/licença e segurança. Não execute scripts desconhecidos sem revisar. Instale/configure por mecanismos suportados no ambiente autorizado; alterações irreversíveis ou permissões novas exigem aprovação. Não grave segredos, use references ao secret store. Não introduza framework novo se o existente resolve.
- Use branch de trabalho, diff mínimo, commits rastreáveis e rollback. Preserve trabalho concorrente. Instalação idempotente: segunda execução não produz arquivos, registros ou configurações duplicados; não mantenha cópias desnecessárias do ZIP.
## Confirmar uso real (não basta copiar)
1. Verifique estrutura e sintaxe, referências, paths, schema e dependências. Rode lint/test/build/bootstrap oficiais que existirem; capture resultado real.
2. Confirme registry/discovery ou mecanismo de instrução realmente utilizado pelo Devin. Prove o carregamento/seleção de cada skill canônica ou merged via mecanismo suportado, log seguro ou exercício funcional em sessão autorizada. Se só puder ler manualmente, classifique manual-only e não afirme instalação nativa.
3. Teste de fumaça: agente novo recebe tarefa de descoberta, localiza skill e documentação, escolhe fonte autorizada, usa procedimento, registra evidência, respeita guardrails. Teste de não regressão para skills existentes e de conflito/precedência, paths relativos e dependências. Teste reexecução idempotente e rollback em ambiente isolado, sem disparar ação AWS desnecessária.
4. Registre versão/commit, mapa source→canonical, config efetiva (sem segredos), comandos, resultado, status discovered/configured/loaded/exercised/blocked, e instrução de reuso. Gate só passa quando carregamento e uso são comprovados ou equivalência suportada validada; não rotule bloqueio como sucesso.
## Continuidade
Agentes futuros começam pelas instruções canônicas do Brain e entrypoint do projeto, consultam manifest e checkpoint e executam apenas ações necessárias. Documente como adicionar/alterar/remover skill, atualizar dependência, validar compatibilidade e recuperar versão. Não replique manualmente catálogos gerados. Mantenha documentação derivada em CI com fonte canônica única.
Referência oficial: https://docs.devin.ai/pt-BR/onboard-devin/repo-setup (confirme mecanismo vigente e disponível).

## CLI canônico
Integre também a CLI e configurações necessárias conforme cli-engineering; faça descoberta de comandos existentes, mapeamento de reuso, instalação idempotente e teste real de execução, não copie wrappers redundantes. Registre paths, versões e mecanismo de chamada por agentes.
