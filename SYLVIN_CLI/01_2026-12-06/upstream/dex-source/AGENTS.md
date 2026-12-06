# Dex CLI — Agent Instructions

O Dex CLI é uma ferramenta independente de Developer Experience, implementada em Go e distribuída como um único executável (`dex`). Priorize simplicidade, segurança, consistência, reutilização e comportamentos verificáveis.

## Contexto e fontes de verdade

- [README.md](README.md): arquitetura, convenções de engenharia, desenvolvimento e contribuição.
- Código, testes e schemas: comportamento implementado e contratos verificáveis.
- [docs/](docs/): documentação do produto e utilização da CLI.
- [Padrão editorial](docs/.vitepress/editorial.md): redação e apresentação da documentação do produto.
- Git e issues: histórico, decisões e planejamento.

Investigue divergências entre documentação, código e testes. Divergências não autorizam alterar contratos ou ampliar o escopo. Centralize no README da raiz apenas arquitetura, organização, convenções transversais, desenvolvimento e contribuição. Não acrescente detalhes específicos de uma entrega, namespace ou implementação, salvo exemplos necessários para explicar a arquitetura geral; preserve contratos específicos no código, testes e issues, e documente o uso público em `docs/` quando disponível. Não crie documentos, READMEs secundários ou estruturas adicionais sem necessidade concreta.

## Agent Skills

Consulte as skills pertinentes à tarefa e carregue somente as referências necessárias.

| Skill | Quando utilizar |
| --- | --- |
| [go-practices](.agents/skills/go-practices/SKILL.md) | Implementação, manutenção e refatoração de código Go. |
| [go-cli](.agents/skills/go-cli/SKILL.md) | Comandos, arquitetura, providers, configuração e experiência no terminal. |
| [go-testing](.agents/skills/go-testing/SKILL.md) | Cenários, testes, cobertura, mutação e relatórios. |
| [go-code-review](.agents/skills/go-code-review/SKILL.md) | Revisão de código, auditoria, segurança e identificação de riscos. |
| [gitlab-workflow](.agents/skills/gitlab-workflow/SKILL.md) | Brainstorming, planejamento, backlog, desenvolvimento, validação, merge requests, integração e releases no GitLab. |

As skills fornecem práticas reutilizáveis; este documento estabelece as convenções e restrições específicas do Dex. Para entregas no GitLab, siga a etapa correspondente e os limites de autorização de `gitlab-workflow`.

## Entregas acompanhadas no GitLab

Utilize `gitlab-workflow` para resolver, iniciar, retomar, validar e submeter entregas. Mantenha uma issue ativa por vez em todo o projeto, independentemente da milestone ou namespace, incluindo implementação, validação, submissão e revisão pendentes. Reconcilie o trabalho existente antes de iniciar outra; exceções ao limite exigem autorização explícita. Uma solicitação explícita para implementar uma issue ou iniciar, continuar ou retomar a implementação de um milestone ou namespace autoriza o ciclo normal de uma entrega elegível, incluindo estados e registros pertinentes da issue, branch de trabalho, implementação, validação, commit, push e MR, salvo restrições expressas. Consultas, validação isolada e investigação fora desse ciclo não concedem essa autorização. Respeite as confirmações das ferramentas, decisões materiais pendentes e os limites de escopo; não inicie uma segunda entrega automaticamente.

Utilize `go-practices`, `go-cli` e `go-testing` conforme as responsabilidades afetadas. Aplique `go-code-review` ao diff completo das alterações Go antes do commit e reavalie após mudanças relevantes. Aplique os limites de autorização de `gitlab-workflow`.

### Governança de entregas

O Dex adota a integração por milestone definida em [development.md](.agents/skills/gitlab-workflow/references/development.md). Use `main` como base estável, `milestone/<IID>-<slug>` para incrementos e `release/vMAJOR.MINOR.PATCH` para estabilização opcional. O IID é o número da milestone no projeto. Preserve a política de uma issue ativa por vez; milestones independentes podem coexistir. Siga [integration.md](.agents/skills/gitlab-workflow/references/integration.md) para encerramento e [releases.md](.agents/skills/gitlab-workflow/references/releases.md) para promoção e publicação. Badges e Pages representam a main; a distribuição permanece restrita a tags protegidas integradas à main.

Confirme proteções, destinos e gates antes de liberar uma MR para integração. As operações complementares do GitLab utilizam `gitlab`, instalado pelo operador conforme [tooling.md](.agents/skills/gitlab-workflow/references/tooling.md), quando disponível. O cadastro de refinamentos e manutenção identificados durante uma entrega está autorizado, conforme [issues.md](.agents/skills/gitlab-workflow/references/issues.md), sem nova consulta. A ordem de tratamento segue [planning.md](.agents/skills/gitlab-workflow/references/planning.md). A autorização não amplia o escopo da implementação nem permite aprovação, merge ou publicação automáticos.

## Fluxo de trabalho

1. Compreenda o objetivo, o comportamento existente e os contratos afetados.
2. Inspecione arquivos, testes e dependências pertinentes.
3. Preserve alterações locais não relacionadas à tarefa.
4. Implemente a menor solução correta, reutilizando os mecanismos existentes.
5. Atualize testes, ajuda, schemas e documentação quando afetados.
6. Execute as verificações aplicáveis e examine os resultados.
7. Informe alterações, evidências, limitações e riscos residuais.

Não execute refactorings incidentais, introduza dependências desnecessárias ou altere contratos públicos sem justificativa e autorização. Não realize commits, pushes, releases ou operações externas mutáveis sem autorização.

## Arquitetura e implementação

Siga o README e as fronteiras verificadas por `internal/commands/architecture_test.go` e `internal/commands/root_test.go`.

- Preserve `main.go` como entrada, `dex` como módulo e executável, `bin/dex` como artefato compilado e `VERSION` como fonte da versão.
- Organize comandos em `internal/commands/<namespace>/<command>/`, com `New() *cobra.Command` e registro pelo namespace correspondente.
- Mantenha na raiz dos namespaces somente `command.go` entre arquivos de produção, os testes e diretórios de comandos e `shared/`.
- Utilize Cobra para argumentos, opções, ajuda e composição dos comandos. Não implemente parsers ou renderizadores de ajuda paralelos.
- Introduza `options.go`, `preflight.go`, `run.go`, `output.go`, `prompt.go`, `plan.go` e `apply.go` conforme as responsabilidades efetivas. Preserve `service/` legado até a migração autorizada; novas capacidades compartilháveis pertencem a `internal/features/`.
- Preserve a validação de entradas antes dos pré-requisitos operacionais. Os comandos de logs mantêm `preflight.go`.
- Reserve `run.go` para orquestração do comando; nomeie arquivos de serviço por responsabilidade.
- Utilize nomes de pacotes correspondentes aos diretórios e preserve dependências acíclicas.
- Em arquivos Go de produção, mantenha `package`, imports, `type`, `const`, `var`, funções e métodos exportados, depois funções e métodos não exportados. Dentro de cada categoria, prefira declarações exportadas antes das privadas; preserve a ordem de inicialização e a vinculação de comentários e diretivas. A organização de testes segue a regra própria abaixo.
- Separe blocos lógicos com linhas em branco, especialmente preparação, validação, execução, tratamento de falhas e retorno. Mantenha atribuição e verificação de seu erro adjacentes. Revise a legibilidade do diff além de `gofmt`; formatação válida não implica código legível.

### Responsabilidades compartilhadas

| Local | Responsabilidade |
| --- | --- |
| `internal/commands/kit/` | Integrações compartilhadas com Cobra, sem carregar inventário ou estado ativo. |
| `internal/commands/<namespace>/shared/` | Adaptadores comuns à CLI e contratos/serviços legados em transição. |
| `internal/features/<namespace>/<capacidade>/` | Capacidades operacionais, validação semântica e contratos tipados independentes de interface. |
| `internal/tui/` | Sessão, App Shell, navegação, páginas e apresentação, sem regras de negócio. |
| `internal/shared/` | Contratos de domínio compartilhados entre namespaces. |
| `internal/core/` | Mecanismos técnicos independentes das operações de domínio e infraestrutura compartilhada existente. |
| `internal/providers/` | Integrações concretas e contratos de comunicação externa. |

Siga as fronteiras do README e preserve as restrições específicas verificadas pelos testes de arquitetura. Features, serviços legados e providers não dependem de bibliotecas de apresentação. Somente `commands/console` inicializa a TUI; páginas não importam comandos, providers, carregadores de configuração ou escritores de auditoria. Providers recebem parâmetros técnicos, sem resolver inventários, contextos ou políticas de negócio. Não importe outro comando para reutilizar operações nem introduza uma camada paralela de CLI. Migre capacidades por entregas independentes, sem criar diretórios vazios ou alterar contratos públicos incidentalmente.

## Inventário e configuração

- O runtime aceita exclusivamente inventários `version: 5`. Consulte [schemas](schemas/v5/), [fixtures](testdata/inventory/v5/) e [modelos e validadores](internal/shared/inventory/v5/).
- Preserve a precedência `DEX_CONFIG` (manifesto index.yaml) → `DEX_ORGS_DIR` → diretório XDG dex/orgs, sem fallback após configuração explícita inválida.
- Utilize os modelos e validadores existentes; não duplique representações YAML ou tipos de inventário.
- Preserve validação estrutural e semântica offline, confinamento e limites dos includes e persistência privada e atômica do contexto ativo. Leituras e seleções inválidas não criam estado.
- Resolva contexto e autorizações antes da execução. Serviços de logs recebem planos e parâmetros autorizados, sem recarregar YAML ou depender de `core/config`.
- Preserve o mesmo plano autorizado entre prévia, confirmação e execução.
- Não infira permissões por IP compartilhado, conexão cadastrada ou seleção de contexto.
- Alterações de contratos YAML devem atualizar conjuntamente schemas, modelos, validadores, fixtures, testes e documentação.

Inventários locais em `config/orgs/`, credenciais e configurações privadas não devem ser versionados nem modificados incidentalmente.

## Interface e linguagem

Utilize identificadores de código em inglês e comentários, documentação, cenários descritivos e mensagens ao usuário em português brasileiro. Preserve nomes técnicos, flags, protocolos e valores de contratos.

Siga a experiência de terminal definida no README e reutilize `internal/core/ui/`, `internal/core/output/` e `internal/commands/kit/`.

- Preserve identidade visual, ajuda, agrupamentos e nomenclatura existentes.
- Utilize um único cabeçalho com ação no gerúndio e contexto em muted, etapas reais, sumário ou interação e resultado verificável, quando aplicáveis.
- Não invente estados, confirmações, durações ou resultados. Preserve o progresso pulsante e a suspensão durante formulários; não anime saídas incompatíveis ou com NO_COLOR ativo.
- Solicite somente informações necessárias, reutilizando o contexto conhecido.
- Preserve códigos de saída e contratos JSON, CSV e Markdown, sem mensagens decorativas misturadas aos dados. `--json` não abre formulários; `--no-input` preserva o comportamento de ajuda quando nenhuma ação é selecionada.
- Em `--verbose`, mantenha diagnósticos úteis e sanitizados, sem truncamento arbitrário nem exposição de segredos.
- Não altere a identidade visual ou a apresentação de comandos não relacionados à tarefa.
- Ao trabalhar na TUI, consulte [tui.md](.agents/skills/go-cli/references/tui.md). Reutilize a identidade semântica existente; mantenha renderização livre de I/O e operações, estado de página isolado, eventos canceláveis e dados não confiáveis sanitizados.

## Segurança e contratos operacionais

Consulte o [guia de segurança](docs/guide/security.md) e os testes dos contratos afetados.

### Autorizações e credenciais

- Respeite bindings explícitos, políticas cumulativas e permissões efetivas dos sistemas externos. Negações prevalecem; não amplie limites por overrides.
- Leitura exige autorização própria. Publicação remota exige capacidade de escrita, conexão e raízes explicitamente autorizadas. Uma sessão incompatível deve ser fechada e recusada.
- FTP sem TLS é proibido em produção e exige autorização explícita e `--allow-insecure` nos demais ambientes. FTPS valida certificados; SSH/SFTP verifica `known_hosts`.
- Não aceite automaticamente identidades remotas desconhecidas nem desative verificações. Oriente a validação independente da impressão digital.
- Preserve o cofre de credenciais via Secret Service e D-Bus, sem exigir executáveis externos como secret-tool. Valide segredos vazios ou malformados sem expor valores.
- Nunca exponha credenciais, tokens, chaves privadas ou conteúdo sensível em código, argumentos, configuração, logs, erros ou relatórios.

### Execução e integridade

- `--dry-run` não realiza os efeitos planejados. Preserve os registros de auditoria previstos pelo ciclo operacional.
- `--no-input` desativa perguntas; não concede autorização nem substitui confirmações obrigatórias.
- Propague cancelamento e limites até I/O. Não apresente sucesso após cancelamento.
- Preserve dados de origem, publicação exclusiva e limpeza restrita aos artefatos pertencentes à execução.
- Feche recursos corretamente, sem repetir efeitos, preservando causas relevantes de falha, incluindo erros de fechamento e limpeza.
- Não declare sucesso diante de falha parcial.

### Operações de logs

Preserve os contratos de `logs list`, `logs get` e `logs search`, incluindo seleção, filtros, formatos, limites e resultados.

- Listagem e coleta remotas exigem `log_bindings`; publicação SFTP exige `transfer_bindings` explícitos para origens, destinos, conexão e raízes, com modo `direct`.
- A prévia remota é offline e não comprova conectividade, autenticação, existência ou tamanho de arquivos; não cria diretórios de coleta.
- Preserve isolamento de organizações, seleção de raízes autorizadas, perfis por tecnologia e diferenças entre amostragem de arquivos e filtragem efetiva de eventos. Não aplique regras WAS a outras plataformas.
- Preserve seleção por projeto e servidor ou ambiente, validação de ambiguidades, limites e compatibilidade das flags. `logs search` permanece local.
- Nunca remova arquivos de origem nem sobrescreva destinos existentes. Não siga links simbólicos na descoberta remota.
- Preserve reserva mínima de 5 GiB para transferências locais, limites configurados e ausência de staging local para publicação remota direta.
- Preserve streaming, integridade, SHA-256, limites de bytes físicos do ZIP e contabilidade dos resultados. Confirme o fechamento de leitores antes de publicar dados; não repita leitura integral apenas para estimar tamanho filtrado.
- Mantenha limpeza de temporários idempotente, sem remover artefatos válidos já publicados. Utilize a limpeza que reporta erros nos fluxos operacionais.
- Falhas após publicação devem preservar caminho, bytes e SHA-256 comprovados, identificar pendências de limpeza e retornar erro, mantendo o contrato estruturado existente.
- Reutilize `internal/core/size/` para apresentação de tamanhos em unidades IEC (base 1024), preservando bytes exatos e a semântica dos aliases existentes.
- Preserve a apresentação de servidores por endereço, agrupamento por raiz e caminhos relativos na saída humana; mantenha caminhos absolutos e bytes exatos nos formatos estruturados.

Consulte `internal/commands/logs/shared/`, os serviços e seus testes para os contratos específicos de coleta, descoberta, transferência e publicação.

### Auditoria

Preserve o ciclo compartilhado em `internal/commands/lifecycle.go`.

- Registre início e fim das operações abrangidas pelo mecanismo. A evolução do ciclo para outras interfaces deve preservar uma única auditoria por operação, sem vincular a autorização à navegação ou à renderização.
- Bloqueie a execução quando a auditoria inicial falhar.
- Retorne erro quando a auditoria final falhar após sucesso operacional.
- Preserve a causa original quando a operação já tiver falhado.
- Não registre argumentos, credenciais, consultas, conteúdo de logs ou mensagens de erro.
- Preserve a separação entre auditoria operacional e saída estruturada.

## Testes e qualidade

Utilize testes Go nativos, fixtures sintéticas e dependências controladas, sem acessar infraestrutura produtiva.

### Organização

- Mantenha um arquivo principal de testes por arquivo de produção. Acrescente cenários ao arquivo existente antes de criar outro.
- Admita separações justificadas por plataforma, build tags, pacote de teste externo, integração ou contratos e fixtures transversais independentes.
- Não multiplique arquivos em função de etapas de cobertura ou refactoring.
- Preserve nomes de funções, subtestes e helpers em inglês, com descrições orientadas ao comportamento. Utilize mensagens de asserção diagnósticas e preserve literais exigidos pelos contratos testados.

Mantenha a ordem das declarações conforme `cmd/testorder`: package e imports; declarações de apoio; testes BDD rastreáveis; testes técnicos; helpers. Preserve a ordem relativa dentro dos grupos, dependências de inicialização, comentários, diretivas e asserções. Consulte o verificador para a classificação de exemplos, benchmarks, fuzz tests e métodos.

### BDD e metadados editoriais

Utilize BDD quando a descrição do comportamento contribuir para entendimento e rastreabilidade.

- Cenários rastreáveis utilizam `// Cenário: DOM-CAPACIDADE-NNN — descrição` no início do corpo do teste, com ID único, estável e conforme o formato existente.
- Os passos Dado, Quando e Então correspondem às verificações reais. Separe o bloco inicial de comentários BDD da primeira instrução com exatamente uma linha em branco; agrupe preparação, ação e asserções por responsabilidade.
- Títulos opcionais `// Cenário: descrição`, sem ID, não classificam o teste como BDD rastreável.
- Títulos de subtestes podem ser associados a linhas de tabelas estáticas quando a correspondência for inequívoca.
- Para subtestes dinâmicos, utilize `// Subteste: "caminho/executado" — descrição` no bloco inicial da função, preservando o caminho exato emitido pelo Go.
- Não invente IDs, traduza identificadores técnicos ou atribua resultados sem correspondência com a execução.

Consulte `internal/tools/testreport/` para os contratos de associação, rastreabilidade e fallback. Preserve os testes com inventários locais condicionados à existência do manifesto; a CI utiliza fixtures sintéticas versionadas.

### Evidências

Não modifique produção ou enfraqueça asserções apenas para satisfazer cobertura ou mutação.

Preserve a separação entre resultados unitários, integração, cobertura consolidada e mutação. Utilize os geradores e scripts existentes, sem mecanismos paralelos. Mantenha HTMLs autocontidos, acessíveis e offline, com tema compartilhado e sem serviços ou dependências adicionais. Preserve JUnit, Cobertura, perfis Go e os resultados de mutação conforme seus contratos.

A consolidação exige fontes compatíveis e execuções válidas. Não publique resultados antigos, parciais ou ausentes como aprovação.

## Desenvolvimento e CI/CD

Utilize as tarefas declaradas em [`.mise.toml`](.mise.toml).

| Tarefa | Finalidade e aplicabilidade |
| --- | --- |
| `mise run lint` | WSL v5, Decorder, Funcorder, Staticcheck, Nolintlint, Errcheck, Dupl, Gocognit e Cyclop em todo o módulo Go, sem alterar o código-fonte; gera relatórios de lint. |
| `mise run quality:code` | Formatação, organização dos testes, lint global, módulos e análise estática; obrigatória para alterações Go. |
| `mise run check` | Gate local para alterações Go; inclui qualidade de código e testes Go. |
| `mise run test` | Testes unitários e relatórios durante desenvolvimento. |
| `mise run test:integration` | Integração Linux e consolidação; obrigatória quando afetar comportamento operacional ou contratos de integração. |
| `mise run coverage` | Suítes disponíveis e cobertura consolidada; alterações Go de produção ou testes. |
| `mise run test:race` | Alterações relacionadas a concorrência, recursos ou execução paralela. |
| `mise run test:mutation --changed` | Mutação incremental dos comportamentos alterados; antes do commit. |
| `mise run build` | Alterações que afetem o executável. |
| `mise run quality:ci` | Alterações na CI/CD, scripts e contratos da automação. |
| `mise run security:deps` | Vulnerabilidades nas dependências Go; alterações de dependências e riscos pertinentes. |
| `mise run docs:build` | Alterações na documentação VitePress. |
| `mise run release:check` | Alterações na configuração de distribuição, sem publicar. |

Utilize `mise run format` para aplicar gofmt, organizar testes com testorder e corrigir espaçamentos com WSL v5. A tarefa modifica arquivos Go em todo o projeto; execute-a quando o escopo autorizar essas alterações e revise o diff.

O lint valida todo o módulo Go, inclusive arquivos novos, com a configuração versionada e sem depender de referências Git. Preserve a análise única e os seis artefatos em `reports/quality/lint/`; o JSON nativo é a fonte dos formatos derivados. Consulte `status.txt` para distinguir análise concluída de falha ou interrupção; nunca reutilize resultados anteriores como evidência atual. Corrija os achados antes da submissão; a exceção de espaçamento inicial preserva o BDD. O Errcheck verifica retornos de erro ignorados, inclusive descartes explícitos com `_`, em produção e testes, incluindo integração. Trate as falhas conforme o contrato; descarte intencional exige justificativa específica. As asserções de tipo permanecem fora dessa regra. Preserve a ordem semântica das declarações e funções e não amplie o escopo de formatação sem autorização.

Registre o destino da issue no preflight com `git config --local branch.<origem>.dex-target <destino>` e confirme a referência remota para simular a governança do merge request com `mise run ci quality:ci`. Utilize a base efetiva da entrega nas verificações que dependem do delta, como mutação incremental.

Execute verificações proporcionais à tarefa, sem repetir gates já comprovados por tarefas equivalentes sobre o mesmo conteúdo. A integração PTY exige Linux e não deve paralelizar sessões de terminal. Quando o ambiente não permitir uma verificação obrigatória, registre a pendência sem declará-la aprovada.

Preserve as metas de 100% de cobertura consolidada de statements instrumentados e 100% de eficácia da mutação no escopo avaliado. Metas não equivalem a thresholds automatizados. Investigue lacunas, sobreviventes, mutantes não cobertos e resultados inconclusivos; registre escopo, denominador e limitações. Resolva desvios pertinentes ou obtenha decisão explícita antes de declarar a entrega pronta, sem reduzir garantias ou criar exclusões artificiais.

Mutation testing é complementar e deve respeitar escopos e limites configurados. `--changed` sem referência compara com HEAD: execute sobre as alterações locais antes do commit; se o delta já estiver commitado, utilize a base pertinente por mecanismo autorizado. A mutação incremental do MR tem escopo e limites próprios e não substitui a análise local nem comprova cobertura do módulo inteiro. Na homologação da milestone e promoção da release, avalie o incremento completo, respeitando os limites e a estratégia de validação autorizada. Não confunda análise incremental de issue com homologação da versão. Ausência legítima de mutantes não significa eficácia de 100%.

Consulte as regras da CI/CD da revisão submetida para verificar os jobs aplicáveis, inclusive segurança estática e secrets. Diferencie gates obrigatórios, jobs agendados e resultados opcionais; `allow_failure` não dispensa investigação de regressões. Confirme evidências no SHA atual e mantenha a MR em Draft enquanto houver pendências impeditivas.

Os jobs da CI reutilizam as tarefas do mise. Mantenha scripts compartilhados em `scripts/` e scripts exclusivos da CI em `.gitlab/ci/scripts/`. Não introduza publicação remota na tarefa local `ci`.

Preserve as políticas de publicação e retenção de artefatos. Não versione relatórios, executáveis, caches ou dados privados.

Alterações exclusivamente documentais exigem validação de estrutura, referências e coerência, sem execução obrigatória de toda a suíte Go. Para instruções de agentes e skills, verifique também consistência de autorizações, transições, critérios e referências; não exija build VitePress quando a documentação do produto não for afetada.

## Critérios de conclusão

- O objetivo foi atendido sem ampliar indevidamente o escopo.
- Contratos, fronteiras arquiteturais e garantias de segurança foram preservados.
- Código, testes, ajuda, schemas e documentação afetados permanecem coerentes.
- Verificações aplicáveis foram executadas e seus resultados são conhecidos.
- Falhas, limitações e verificações não executadas foram informadas.
- Não foram introduzidos arquivos, dependências ou abstrações desnecessários.

Em revisões de código, apresente achados fundamentados, priorizados e acionáveis. Não modifique arquivos quando a solicitação estiver restrita à revisão.
