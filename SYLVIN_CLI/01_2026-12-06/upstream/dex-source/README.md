# Dex CLI

**Developer Experience para engenharia de software.**

O Dex é uma ferramenta de linha de comando desenvolvida em Go para simplificar tarefas recorrentes do ciclo de engenharia de software, por meio de operações reutilizáveis em diferentes projetos, tecnologias e ambientes.

> A operação é genérica. O contexto é configurável. O resultado é previsível.

Com suporte à execução interativa e por argumentos, o Dex permite padronizar operações, reduzir tarefas manuais e integrar comandos a fluxos de automação.

[Documentação](docs/index.md) · [Referência CLI](docs/reference/index.md)

## Primeiros passos

O projeto utiliza [mise](https://mise.jdx.dev/) para gerenciar as ferramentas e padronizar as tarefas de desenvolvimento, conforme definido em [`.mise.toml`](.mise.toml).

Com Git, mise e Bash instalados, execute na raiz do repositório:

```sh
mise install
mise exec -- go mod download
mise run build
./bin/dex --help
```

O build gera o executável `bin/dex`, pronto para uso local.

A compilação e os testes automatizados não exigem a configuração de inventários, servidores ou credenciais reais.

Para configurar e utilizar a CLI, consulte o guia de [primeiro uso](docs/guide/getting-started.md).

## Arquitetura

O Dex é organizado como uma aplicação modular em Go, distribuída em um único executável. A arquitetura separa as interfaces de interação das capacidades operacionais, dos mecanismos técnicos e das integrações externas.

A CLI por argumentos e a interação assistida utilizam Cobra e Huh. A arquitetura também prevê uma TUI (Terminal User Interface) com Bubble Tea. As modalidades traduzem entradas em contratos tipados, acionam as mesmas capacidades e apresentam resultados sem duplicar regras de negócio, validações, autorizações ou auditoria.

```mermaid
flowchart TD
    A["CLI / Interativo"] --> B["Commands"]
    B --> C["Features"]
    B --> T["TUI"]
    T --> C
    C --> D["Core"]
    C --> E["Shared"]
    C --> F["Providers"]
```

O diagrama representa a arquitetura aprovada para evolução incremental, não a disponibilidade de todas as interfaces ou a migração concluída dos serviços existentes. Somente o comando de entrada do console pode inicializar a TUI; ela não depende dos comandos Cobra. As capacidades não dependem de apresentação. A separação favorece a reutilização, o isolamento das integrações e os testes independentes da interface.

### Estrutura do projeto

O código-fonte está organizado por responsabilidade, separando as operações da CLI dos mecanismos compartilhados, integrações e recursos de desenvolvimento.

```text
.
├── main.go             # Ponto de entrada e inicialização da aplicação
├── internal/
│   ├── commands/      # CLI convencional e interação assistida; serviços legados em transição
│   ├── features/      # Capacidades operacionais independentes da interface (estrutura prevista)
│   ├── tui/           # Console e páginas (estrutura prevista)
│   ├── core/           # Funcionalidades de uso comum, independentes dos comandos e das regras de negócio
│   ├── shared/         # Modelos, contratos e validações compartilhados entre os componentes
│   ├── providers/      # Implementações responsáveis pela comunicação com sistemas e serviços externos
│   └── tools/          # Funcionalidades de suporte às ferramentas de desenvolvimento e qualidade
├── cmd/                # Pontos de entrada dos executáveis auxiliares utilizados no desenvolvimento
├── schemas/            # Especificações da estrutura e dos contratos dos arquivos de configuração
├── testdata/           # Dados e cenários utilizados pelos testes automatizados
├── tests/
│   └── integration/    # Testes que verificam o comportamento integrado dos componentes da aplicação
├── scripts/            # Scripts de automação das tarefas de desenvolvimento, testes e distribuição
├── docs/               # Documentação do produto, guias de utilização e referência dos comandos
└── .gitlab/
    └── ci/             # Definições dos jobs e recursos compartilhados pela pipeline de CI/CD
```

Os comandos públicos do Dex estão em `internal/commands/`. O diretório `cmd/` contém executáveis auxiliares utilizados no desenvolvimento, sem integrar a interface pública da CLI. Os diretórios `features/` e `tui/` são introduzidos quando houver implementações concretas; serviços legados permanecem nos comandos até sua migração autorizada, preservando os testes e contratos.

### Fronteiras e interfaces

| Pacote | Responsabilidade |
| --- | --- |
| `commands` | Adaptar argumentos, flags e formulários assistidos; apresentar resultados e códigos de saída. |
| `features` | Coordenar casos de uso, validação semântica, contexto autorizado, ciclo operacional e resultados tipados. |
| `tui` | Gerenciar sessão, navegação, foco, estado e apresentação; consumir capacidades compartilhadas. |
| `core` | Fornecer mecanismos técnicos; `core/ui` e `core/output` atendem à apresentação. |
| `shared` | Manter contratos de domínio transversais. |
| `providers` | Implementar comunicação externa sem assumir decisões de negócio. |

As capacidades podem consumir outras capacidades, mecanismos técnicos, contratos compartilhados e providers, mas não comandos, TUI ou pacotes de apresentação. A TUI não executa comandos Cobra nem interpreta suas saídas; utiliza contratos de features e mecanismos de apresentação, sem acessar providers ou contornar resolução de contexto e auditoria. Core, shared e providers não dependem de features ou TUI. Preserve as fronteiras específicas existentes, inclusive dos serviços legados.

A TUI utiliza um App Shell com header, barra de contexto, sidebar, área principal substituível, status bar e footer contextual. A inicialização será explícita por `dex console`, sem substituir o menu atual. As regiões compartilhadas permanecem estáveis durante a navegação; cada página controla seu conteúdo e estado local. Consulte a [referência de TUI](.agents/skills/go-cli/references/tui.md) para as convenções de implementação.

### Inventário e contexto

O Dex utiliza um inventário declarativo em YAML para centralizar as informações de organizações, projetos, ambientes e recursos externos, permitindo reutilizá-las em diferentes operações.

O contexto identifica a organização, o projeto e o ambiente em que uma operação será executada. A partir dele, o Dex resolve os recursos, as conexões, as configurações e as autorizações aplicáveis.

Essa abordagem permite evoluir as operações independentemente dos ambientes e das tecnologias utilizadas, evitando configurações repetitivas e dependências específicas de cada projeto.

<details>
<summary>Conhecer o modelo conceitual do inventário</summary>

O modelo reúne as principais entidades e os relacionamentos do inventário. A existência de um contrato de configuração não implica que todos os comandos e providers correspondentes estejam implementados.

| Entidade | Responsabilidade |
| --- | --- |
| Organization | Identifica a organização e estabelece o escopo de isolamento das configurações. |
| Project | Representa um projeto de software e suas características técnicas. |
| Environment | Identifica um ambiente e suas características operacionais. |
| Context | Relaciona um projeto e um ambiente dentro de uma organização. |
| Resource | Representa um recurso externo utilizado pelas operações. |
| Connection | Define os parâmetros de comunicação e autenticação de um recurso. |
| Integration | Representa a integração com um sistema ou serviço externo. |
| Binding | Define os vínculos e as autorizações entre contextos, recursos e operações. |
| Preset | Agrupa configurações reutilizáveis para determinadas operações. |
| Policy | Estabelece restrições e limites aplicáveis à execução das operações. |

O inventário descreve configurações e relacionamentos, sem armazenar credenciais em texto aberto ou executar operações por conta própria.

</details>

<details>
<summary>Entender a resolução do contexto e das autorizações</summary>

```mermaid
flowchart TD
    A["Command"] --> B["Context"]
    B --> C["Inventory"]
    C --> D["Validation"]
    D --> E["Execution Plan"]
    E --> F["Service"]
    F --> G["Provider"]
```

O diagrama ilustra o fluxo conceitual de uma operação que utiliza o inventário e uma integração externa. A resolução do contexto e a validação dos pré-requisitos antecedem a execução; nem todo comando exige um plano formal ou um provider.

Os serviços recebem as informações necessárias à execução, sem consultar diretamente os arquivos YAML. Os providers recebem os parâmetros técnicos de comunicação, sem assumir responsabilidades de autorização ou resolução do contexto.

A estrutura dos documentos é definida em [schemas/](schemas/), enquanto os modelos e as validações semânticas estão em [internal/shared/inventory/](internal/shared/inventory/). Os JSON Schemas utilizam Draft 2020-12 e referências locais. Alterações de contrato devem atualizar conjuntamente schemas, modelos, validadores e testes.

A seleção de um contexto não concede permissões automaticamente. As autorizações devem respeitar os vínculos, as políticas do inventário e as permissões efetivas dos sistemas externos.

A validação estrutural verifica campos e tipos; a validação semântica verifica referências, isolamento e restrições sem acessar a rede. O preflight verifica as capacidades implementadas e os pré-requisitos da operação.

Os parâmetros configuráveis seguem a precedência definida pelo domínio: defaults, preset, organização, projeto, ambiente, contexto e vínculo, com flags apenas quando expressamente permitidas. As políticas são restrições cumulativas: negações prevalecem, limites não podem ser ampliados e exigências de confirmação e auditoria não podem ser dispensadas por overrides. Conexões e recursos declarados não concedem autorização de execução.

</details>

Consulte o [guia de inventário](docs/guide/organizations.md) para conhecer a estrutura dos arquivos e os exemplos de configuração.

### Convenções

O desenvolvimento do Dex prioriza simplicidade, legibilidade, reutilização e separação de responsabilidades. A organização do código deve acompanhar a complexidade das operações, sem introduzir estruturas ou abstrações desnecessárias.

- **Nomenclatura:** utilize inglês nos identificadores do código e português brasileiro nos comentários, na documentação, nos cenários de teste e nas mensagens apresentadas ao usuário.
- **Organização:** mantenha os comandos agrupados por namespace, com arquivos e pacotes nomeados de acordo com suas responsabilidades.
- **Responsabilidades:** separe apresentação, coordenação de capacidades, lógica operacional e comunicação externa.
- **Reutilização:** compartilhe regras e contratos na capacidade apropriada, evitando duplicação e acoplamento entre interfaces.
- **Contratos:** preserve o comportamento dos argumentos, opções, formatos de saída e códigos de retorno.
- **Segurança:** valide os pré-requisitos e as autorizações antes da execução, respeitando os limites operacionais, o cancelamento e a integridade dos dados.

As fronteiras arquiteturais são verificadas pelos [testes de arquitetura](internal/commands/architecture_test.go).

<details>
<summary>Organização dos namespaces e comandos</summary>

Os comandos são organizados em `internal/commands/<namespace>/<command>/`. Cada comando disponibiliza um construtor `New() *cobra.Command`, registrado pelo namespace correspondente.

A estrutura abaixo representa a organização legada de um comando com responsabilidades distintas; na evolução, a lógica operacional compartilhada passa para `features/<namespace>/<capacidade>/`.

```text
internal/commands/
└── logs/
    ├── command.go      # Definição do namespace e registro dos seus comandos
    ├── shared/         # Modelos, contratos e funcionalidades comuns ao namespace
    └── get/
        ├── command.go  # Definição do comando, argumentos, opções e ajuda
        ├── options.go  # Representação e validação dos parâmetros de entrada
        ├── preflight.go # Verificação do contexto, autorizações e pré-requisitos
        ├── run.go      # Coordenação das etapas e do fluxo de execução
        ├── output.go   # Formatação e apresentação dos resultados da operação
        └── service/    # Implementação da lógica da operação, independente da CLI
```

Apenas `command.go` é obrigatório. Os demais arquivos e diretórios são introduzidos conforme as necessidades da operação. Não crie novos serviços dentro de comandos para capacidades destinadas ao compartilhamento; mantenha adaptadores de entrada e saída nos comandos e migre os serviços legados por entregas verificáveis.

Responsabilidades adicionais podem ser isoladas em arquivos como `prompt.go`, `plan.go` e `apply.go`, quando necessário.

Utilize [Cobra](https://github.com/spf13/cobra) para a definição dos comandos, argumentos, opções e ajuda, sem criar mecanismos paralelos para essas responsabilidades.

</details>

<details>
<summary>Experiência no terminal</summary>

A interface de linha de comando deve proporcionar uma experiência consistente, tanto na execução interativa quanto na utilização por argumentos.

A saída humana é organizada em três blocos, quando aplicáveis: ação e contexto com etapas de progresso; sumário ou interação; resultado verificável. Omita blocos desnecessários e não repita informações.

```text
● Listando logs · app / development

    ✓ Parâmetros validados
    ✓ Permissões verificadas
    ✓ Arquivos consultados

✓ Listagem concluída · 2 arquivos
```

O exemplo representa a organização conceitual da saída no terminal.

- Apresente somente etapas efetivamente executadas.
- Utilize informações de contexto sem redundâncias.
- Informe resultados, avisos e falhas de maneira objetiva.
- Preserve a legibilidade dos formatos estruturados, sem elementos decorativos.
- Reutilize os componentes de apresentação e interação existentes.
- Em formulários, solicite apenas informações necessárias, suspenda a animação durante a interação e preserve as confirmações exigidas pelas políticas.
- Em saídas não interativas, mantenha estados legíveis sem animações; cores não devem ser a única indicação de estado.

A experiência no terminal utiliza os componentes compartilhados de `internal/core/ui/`, `internal/core/output/` e `internal/commands/kit/`, com suporte das bibliotecas Cobra, Huh e Lip Gloss.

</details>

<details>
<summary>Contratos de execução e segurança</summary>

As operações devem preservar garantias consistentes, independentemente da interface utilizada. As opções abaixo descrevem os contratos dos comandos que as oferecem:

| Contrato | Comportamento esperado |
| --- | --- |
| `--dry-run` | Apresenta a prévia da operação sem produzir os efeitos previstos para a execução efetiva. |
| `--no-input` | Desativa a interação sem ignorar autorizações ou confirmações obrigatórias. |
| `--json` | Disponibiliza resultados estruturados, sem elementos decorativos no stdout. |
| `--verbose` | Complementa a saída com informações de diagnóstico, sem expor dados sensíveis. |
| Cancelamento | Interrompe a execução de forma controlada, respeitando a integridade dos dados. |
| Auditoria | Registra informações operacionais sem armazenar credenciais ou conteúdo sensível. |

Os comandos devem respeitar as autorizações e os limites definidos pelo inventário, assim como as permissões efetivas dos sistemas externos.

Em operações com arquivos, preserve a origem, evite sobrescritas e restrinja a limpeza de resultados parciais aos artefatos criados pela própria execução. Os providers devem validar a identidade dos servidores conforme o protocolo, e as operações devem respeitar as raízes autorizadas; uma capacidade de leitura não concede autorização de escrita.

Consulte o guia de [segurança](docs/guide/security.md) para conhecer as orientações de utilização.

</details>

## Desenvolvimento

As tarefas de desenvolvimento são centralizadas no mise e compartilham os mesmos scripts utilizados pela CI/CD, mantendo a consistência entre as verificações locais e automatizadas.

Durante o desenvolvimento, utilize as seguintes tarefas para formatar, validar e compilar o código:

```sh
mise run format
mise run check
mise run build
```

| Tarefa | Responsabilidade |
| --- | --- |
| `format` | Formata o código Go, organiza os testes e corrige espaçamentos com WSL v5. |
| `lint` | Valida espaçamento, ordem, análise estática, tratamento de erros, supressões, duplicação e complexidade em todo o módulo Go, sem modificar o código-fonte, e gera relatórios de lint. |
| `check` | Verifica a formatação, a organização dos testes, a integridade dos módulos, o lint global, a análise estática e os testes automatizados. |
| `build` | Compila o código-fonte e gera o executável da aplicação. |

Para conhecer todas as tarefas disponíveis, execute `mise tasks ls` ou consulte o arquivo [`.mise.toml`](.mise.toml).

### Testes e qualidade

A estratégia de qualidade do Dex combina testes automatizados, análise estática, cobertura de código e testes de mutação. O objetivo é assegurar a confiabilidade das operações, preservar os contratos existentes e prevenir regressões durante a evolução do projeto.

| Tarefa | Responsabilidade |
| --- | --- |
| `mise run quality:code` | Verifica a formatação, a organização dos testes, os módulos, o lint global e a análise estática do código. |
| `mise run test` | Executa os testes unitários e gera relatórios de execução e cobertura. |
| `mise run coverage` | Executa as suítes disponíveis e consolida os resultados de cobertura no Linux. |
| `mise run test:race` | Detecta condições de corrida durante a execução dos testes. |
| `mise run test:mutation --changed` | Avalia a eficácia dos testes sobre os arquivos Go de produção alterados e elegíveis. |

Os testes devem verificar comportamentos observáveis, contemplando cenários de sucesso, falha, limites, cancelamento e segurança, quando aplicáveis. A execução utiliza dados sintéticos e dependências controladas, sem depender de ambientes de produção.

<details>
<summary>Relatórios de qualidade de código</summary>

As tarefas `mise run lint` e `mise run quality:code` executam uma única análise global e disponibilizam os resultados em `reports/quality/lint/`.

```text
reports/quality/lint/
├── lint.txt                     # Saída textual da análise
├── lint.stderr.txt              # Diagnósticos da ferramenta
├── lint.json                    # Inventário nativo do Golangci-lint
├── lint.html                    # Relatório HTML autocontido
├── gl-code-quality-report.json  # Diagnósticos no formato Code Quality
└── status.txt                   # Estado, etapa e códigos de saída
```

O HTML permite consultar ocorrências por arquivo, linter e severidade. O JSON nativo é preservado, e os demais formatos são derivados sem repetir a análise.

Consulte `status.txt` antes de interpretar os resultados. Os estados `clean` e `violations` indicam uma análise concluída; `running` e `failed` não representam um inventário final válido. O gate continua bloqueando violações e falhas de execução. Os relatórios anteriores são invalidados a cada execução; não execute simultaneamente tarefas que compartilham o mesmo diretório.

No GitLab, o job `quality:code` disponibiliza os artefatos da execução, inclusive quando há violações, por 14 dias, com acesso de developer ou superior. O relatório Code Quality alimenta a comparação de diagnósticos na Merge Request quando existem relatórios válidos para origem e destino. A ausência do relatório em uma análise interrompida ou inválida não equivale a zero ocorrências.

</details>

<details>
<summary>Estratégia de testes</summary>

| Estratégia | Finalidade |
| --- | --- |
| Testes unitários | Validar comportamentos e responsabilidades dos componentes de forma isolada. |
| Testes de integração | Verificar a interação entre os componentes e o comportamento da aplicação durante sua execução. |
| Testes de arquitetura | Assegurar o cumprimento das convenções estruturais e das fronteiras entre os componentes. |
| Testes de concorrência | Identificar condições de corrida no acesso a recursos compartilhados. |
| Testes de mutação | Avaliar a capacidade dos testes de detectar alterações introduzidas artificialmente no código de produção. |

Os testes de arquitetura fazem parte da suíte automatizada. Os testes de concorrência e mutação complementam as verificações convencionais.

A cobertura indica quais partes do código foram exercitadas pelos testes, enquanto a mutação avalia a capacidade dos testes de identificar alterações de comportamento. Essas métricas são complementares e não substituem a análise dos cenários.

</details>

<details>
<summary>Organização e escrita dos testes</summary>

Os testes unitários permanecem próximos ao código de produção, seguindo as convenções da linguagem Go.

```text
internal/commands/logs/get/
├── options.go
├── options_test.go
├── preflight.go
├── preflight_test.go
├── run.go
├── run_test.go
├── output.go
├── output_test.go
└── service/
    ├── collect.go
    └── collect_test.go
```

- Mantenha um arquivo de testes principal por arquivo de produção, salvo quando houver necessidades específicas de plataforma, integração ou responsabilidades transversais.
- Utilize nomes de funções de teste em inglês e descreva os cenários em português brasileiro.
- Adote cenários orientados ao comportamento, utilizando a abordagem BDD quando aplicável.
- Reutilize fixtures, simuladores e implementações falsas para controlar as dependências externas.
- Acrescente novos cenários aos arquivos existentes antes de criar estruturas adicionais.

As fixtures do inventário em [testdata/inventory/](testdata/inventory/) separam cenários válidos (`valid/`) de casos inválidos (`invalid/`). Ao alterar contratos, mantenha os exemplos positivos e negativos correspondentes, com a expectativa registrada em `expected.json` para os casos inválidos. Expectativas de preflight não comprovam suporte operacional.

Exemplo de cenário no pacote `internal/core/size/`, simplificado a partir dos testes existentes:

```go
func TestFormatUsesBinaryUnits(t *testing.T) {
	// Cenário: Apresenta tamanhos de arquivos em unidades binárias
	// Dado um tamanho de 1024 bytes.
	// Quando o tamanho for formatado.
	// Então o resultado deve representar 1 KiB.
	if got := Format(1024); got != "1.0 KiB" {
		t.Errorf("Format(1024) = %q, esperado %q", got, "1.0 KiB")
	}
}
```

Priorize testes determinísticos, independentes e capazes de demonstrar o comportamento esperado, evitando cenários criados exclusivamente para aumentar a cobertura.

</details>

<details>
<summary>Relatórios de execução e cobertura</summary>

Os relatórios automatizados são disponibilizados em `reports/test/`, organizados por suíte e finalidade.

```text
reports/test/
├── unit/                 # Resultados exclusivos dos testes unitários
├── integration/          # Resultados exclusivos dos testes de integração
├── mutation/             # Resultados dos testes de mutação por escopo
├── tests.html            # Relatório consolidado de execução dos testes
├── coverage.html         # Relatório consolidado de cobertura de código
├── coverage.xml          # Cobertura consolidada no formato Cobertura
├── coverage.out          # Perfil consolidado de cobertura no formato Go
├── summary.txt           # Resumo da cobertura consolidada
└── mutation.html         # Relatório mais recente dos testes de mutação
```

Os relatórios HTML permitem navegar pelos resultados e identificar cenários, falhas e oportunidades de melhoria.

Cada suíte possui seus próprios artefatos de execução e cobertura, incluindo relatórios JUnit e Cobertura, quando aplicáveis à execução.

A consolidação é realizada no Linux após a execução bem-sucedida das suítes unitária e de integração sobre as mesmas fontes.

</details>

<details>
<summary>Execução por escopo</summary>

**Testes unitários e de integração:**

```sh
mise run test:unit
mise run test:integration
```

**Testes de um pacote específico:**

```sh
mise exec -- go test ./internal/commands/logs/...
```

**Testes de mutação:**

```sh
# Arquivos de produção alterados
mise run test:mutation --changed

# Alterações em relação a uma referência Git
mise run test:mutation --changed main

# Arquivo ou diretório específico
mise run test:mutation --path internal/core/size

# Módulo completo
mise run test:mutation
```

A execução incremental dos testes de mutação permite concentrar a análise no código alterado, reduzindo o custo de validação durante o desenvolvimento.

</details>

<details>
<summary>Requisitos e considerações de execução</summary>

- Os testes de integração de terminal (PTY) exigem Linux com `/dev/ptmx` e `/dev/pts` disponíveis e, para a tarefa `test:integration`, resultados unitários compatíveis com as fontes atuais. Mantenha os cenários isolados, com diretórios temporários, inventários sintéticos e serviços de teste controlados, sem credenciais ou infraestrutura reais. Não paralelize as sessões de terminal.
- Fora do Linux, a tarefa `coverage` executa somente a suíte unitária.
- Os testes de concorrência exigem CGO e um compilador C compatível.
- Os testes de mutação utilizam Gremlins, instalado sob demanda, e requerem Linux, Bash, Python 3 e os utilitários utilizados pelo script de execução.
- Os testes que exercitam transferências locais precisam de espaço em disco suficiente para respeitar a reserva operacional de 5 GiB.
- Os relatórios são artefatos gerados durante as verificações e não devem ser versionados.

</details>

### CI/CD

O Dex utiliza GitLab CI/CD para automatizar as verificações de qualidade, a compilação, os testes, as análises de segurança e a distribuição dos artefatos do projeto.

A pipeline seleciona as verificações aplicáveis conforme o evento e os arquivos alterados, evitando execuções redundantes e preservando os controles necessários à integração e à publicação.

```mermaid
flowchart LR
    A["Quality"] --> B["Build"]
    B --> C["Test"]
    C --> D["Security"]
    D --> E["Release"]
    E --> F["Deploy"]
```

| Estágio | Responsabilidade |
| --- | --- |
| `quality` | Verifica a conformidade do código e a integridade das configurações da CI/CD. |
| `build` | Compila o executável da CLI e o site de documentação. |
| `test` | Executa as verificações automatizadas e gera os relatórios de testes e cobertura. |
| `security` | Analisa vulnerabilidades, dependências, exposição de segredos e composição do software. |
| `release` | Empacota os executáveis, gera checksums e controla a publicação das versões. |
| `deploy` | Publica o site de documentação no GitLab Pages. |

O diagrama representa a ordem dos estágios. A execução dos jobs depende das regras de seleção e das dependências estabelecidas na pipeline.

A configuração está centralizada em [`.gitlab-ci.yml`](.gitlab-ci.yml), com os jobs e recursos compartilhados organizados em [`.gitlab/ci/`](.gitlab/ci/).

<details>
<summary>Organização da pipeline</summary>

```text
.
├── .gitlab-ci.yml      # Definição do workflow, estágios e composição da pipeline
└── .gitlab/
    └── ci/
        ├── common.yml  # Configurações compartilhadas, ambientes, caches e regras de execução
        ├── quality.yml # Verificações de qualidade do código e da configuração da CI/CD
        ├── build.yml   # Compilação do executável e do site de documentação
        ├── test.yml    # Execução dos testes e geração dos relatórios de qualidade
        ├── security.yml # Análises automatizadas de segurança e composição do software
        ├── release.yml # Empacotamento, versionamento e publicação dos executáveis
        ├── pages.yml   # Publicação da documentação no GitLab Pages
        └── scripts/    # Scripts auxiliares específicos do ambiente de CI/CD
```

As tarefas compartilhadas entre o desenvolvimento local e a pipeline permanecem em `scripts/` e são executadas por meio do mise.

Os scripts em `.gitlab/ci/scripts/` concentram responsabilidades específicas da integração com o GitLab.

</details>

<details>
<summary>Eventos e critérios de execução</summary>

| Evento | Comportamento |
| --- | --- |
| Push | Executa as verificações aplicáveis aos arquivos alterados. |
| Merge request | Valida as alterações propostas e a configuração da pipeline. |
| Push na branch padrão | Valida as alterações integradas e permite a publicação da documentação quando aplicável. |
| Execução agendada | Executa verificações recorrentes, incluindo concorrência e composição do software. |
| Execução manual | Permite iniciar verificações da pipeline sob demanda. |
| Tag protegida | Executa as verificações e o empacotamento necessários à distribuição de uma versão. |

A pipeline evita execuções duplicadas de push em branches de trabalho com merge request aberta. Pushes nas branches de integração e na main mantêm as verificações pós-merge.

Os testes de mutação na CI não bloqueiam a pipeline. A variável `DEX_MUTATION_MODE` define o escopo:

| Modo | Execução |
| --- | --- |
| `off` | Desabilita a mutação. |
| `changed` (padrão) | Manual em merge requests detached e automática em pushes com alterações Go na branch padrão e nas milestones/releases protegidas; seleciona os arquivos Go de produção alterados. |
| `full` | Automática em pushes com alterações Go e agendamentos na branch padrão protegida; manual em pipelines iniciadas pela interface na branch padrão ou em milestones/releases protegidas. |

Configure o modo em **Settings → CI/CD → Variables**. Para uma análise completa periódica, sobrescreva a variável com `full` no agendamento da branch padrão. O orçamento é de até 3.000 segundos em ambos os modos, com timeout de uma hora no job. A cobertura considera o módulo Go, sem limite de arquivos, linhas ou pacotes no delta. O executor local da CI homologa o modo incremental; use `mise run test:mutation` para analisar todo o módulo localmente.

O badge `mutation` apresenta a eficácia da última análise completa válida. As análises incrementais não alteram esse indicador; seus resultados permanecem nos relatórios dos respectivos jobs.

As regras de execução e seleção dos jobs são definidas nos arquivos YAML da pipeline.

</details>

<details>
<summary>Verificações de segurança</summary>

A pipeline incorpora mecanismos complementares de segurança:

| Verificação | Finalidade |
| --- | --- |
| SAST | Identifica potenciais vulnerabilidades no código-fonte por meio de análise estática. |
| Dependency scanning | Identifica vulnerabilidades conhecidas nas dependências Go. |
| Secret detection | Identifica credenciais e outros segredos expostos no repositório. |
| SBOM | Gera o inventário de componentes e dependências do software no formato CycloneDX. |

As verificações são selecionadas conforme o contexto da execução e possuem critérios de aprovação definidos na pipeline.

Os resultados são disponibilizados como artefatos dos respectivos jobs, permitindo a análise dos achados.

</details>

<details>
<summary>Execução local da pipeline</summary>

A execução local utiliza Docker e GitLab CI Local para reproduzir os jobs definidos no repositório, sem depender de uma execução remota no GitLab.

Com essas ferramentas instaladas, consulte os jobs disponíveis:

```sh
mise run ci list
```

Execute as verificações conforme a necessidade:

```sh
mise run ci quality:ci
mise run ci quality:code
mise run ci build:cli
mise run ci test:unit
mise run ci test:integration
mise run ci security:deps
mise run ci build:docs
```

Para consultar as opções do executor local:

```sh
mise run ci help
```

A execução local complementa as tarefas diretas do mise, permitindo validar os ambientes, scripts e dependências utilizados pela pipeline.

A publicação remota de versões é bloqueada pelo executor local.

</details>

<details>
<summary>Release e distribuição</summary>

O versionamento utiliza o arquivo `VERSION` como referência padrão para as compilações locais e tags protegidas no formato `vMAJOR.MINOR.PATCH` para a distribuição de versões.

O processo de release utiliza GoReleaser para gerar os executáveis, pacotes de distribuição e checksums.

```mermaid
flowchart TD
    A["Protected Tag"] --> B["Quality and Tests"]
    B --> C["Security"]
    C --> D["Package"]
    D --> E["Manual Publish"]
    E --> F["GitLab Release"]
```

A tag deve corresponder ao conteúdo de `VERSION` e identificar um commit integrado à branch padrão. A publicação exige a conclusão das verificações obrigatórias aplicáveis e o acionamento manual do job de publicação no GitLab.

A documentação possui um fluxo independente, sendo publicada no GitLab Pages a partir das alterações aplicáveis integradas à branch padrão.

</details>

## Documentação

A documentação do produto utiliza [VitePress](https://vitepress.dev/) e está organizada em guias de utilização e uma referência técnica dos comandos da CLI.

Os guias explicam conceitos e procedimentos de utilização, enquanto a Referência CLI é gerada a partir das definições dos comandos no Cobra.

- [Introdução](docs/guide/introduction.md)
- [Guias de utilização](docs/guide/index.md)
- [Referência CLI](docs/reference/index.md)

<details>
<summary>Estrutura da documentação</summary>

```text
docs/
├── index.md           # Página inicial e apresentação do produto
├── guide/             # Guias de utilização, conceitos e exemplos práticos
├── reference/         # Referência técnica gerada a partir dos comandos da CLI
├── public/            # Recursos estáticos utilizados pela documentação
├── .vitepress/
│   ├── config.mts     # Configuração do site, navegação e comportamento
│   ├── editorial.md   # Diretrizes de escrita e organização do conteúdo
│   └── theme/         # Identidade visual, estilos e componentes personalizados
├── package.json       # Dependências e tarefas do projeto de documentação
└── bun.lock           # Registro das versões resolvidas das dependências
```

A documentação do produto permanece separada das orientações de desenvolvimento apresentadas neste README.

</details>

<details>
<summary>Desenvolvimento e validação local</summary>

Para instalar as dependências e iniciar o servidor de desenvolvimento, execute na raiz do repositório:

```sh
(cd docs && mise exec -- bun ci)
mise run docs:dev
```

O servidor permite visualizar as alterações na documentação durante a edição dos arquivos.

Para validar a documentação antes de integrar as alterações:

```sh
mise run docs:build
```

Essa tarefa instala as dependências conforme o lockfile, executa a auditoria de segurança e compila o site para publicação.

</details>

<details>
<summary>Geração da Referência CLI</summary>

A árvore de comandos do Cobra é a fonte de verdade das assinaturas, descrições, argumentos e opções da CLI.

A Referência CLI deve ser regenerada sempre que houver alterações que afetem a interface pública dos comandos.

```sh
mise run build
./bin/dex docs generate
```

Os arquivos são gerados em `docs/reference/` e não devem ser editados manualmente.

Revise as alterações geradas e atualize os guias relacionados quando necessário, mantendo a documentação alinhada ao comportamento da aplicação.

</details>

<details>
<summary>Diretrizes editoriais</summary>

A documentação deve facilitar a compreensão do produto e a execução de tarefas reais, seguindo os princípios de clareza, objetividade e consistência.

- Utilize português brasileiro, preservando os termos técnicos.
- Organize o conteúdo em uma sequência natural de entendimento.
- Priorize exemplos práticos, reproduzíveis e contextualizados.
- Diferencie funcionalidades implementadas de propostas futuras.
- Utilize conteúdo expansível para informações complementares.
- Evite duplicar informações disponíveis na Referência CLI.
- Preserve a consistência visual e a acessibilidade do site.

Consulte o [padrão editorial](docs/.vitepress/editorial.md) para conhecer as diretrizes de escrita, organização e apresentação da documentação.

</details>

A publicação da documentação é automatizada pela CI/CD no GitLab Pages.

## Contribuição

As contribuições devem preservar a consistência arquitetural, a qualidade do código e a compatibilidade dos contratos existentes, mantendo as alterações objetivas, verificáveis e proporcionais à necessidade identificada.

O fluxo de contribuição contempla as seguintes etapas:

1. Compreender a necessidade, o comportamento existente e os impactos da alteração.
2. Criar uma branch a partir da branch de destino.
3. Implementar a alteração e atualizar os testes e a documentação relacionados.
4. Executar as verificações de qualidade aplicáveis.
5. Registrar as alterações em commits claros e objetivos.
6. Abrir uma merge request para revisão e integração.

As convenções de arquitetura, desenvolvimento e qualidade estão descritas neste README. As orientações específicas para agentes de engenharia estão disponíveis em [`AGENTS.md`](AGENTS.md).

<details>
<summary>Planejamento e acompanhamento</summary>

O GitLab é utilizado para planejar entregas incrementais: iniciativas agrupam objetivos relacionados e o board Development acompanha o trabalho. Issues organizam o trabalho, milestones organizam as entregas e releases organizam as publicações.

```mermaid
flowchart LR
    A["Issues"] --> B["Milestone"]
    B --> C["Homologação"]
    C --> D["Promoção à main"]
    D --> E["Release"]
```

Inicie uma issue com escopo, aceite e dependências definidos. Após merge humano na milestone e verificações aplicáveis, conclua a issue se o aceite estiver completo. Homologue a milestone como incremento funcional antes de promover à main. Defina a versão apenas na preparação da publicação; uma release pode reunir milestones homologadas.

Utilize os [templates de issues](.gitlab/issue_templates/) e de [merge request](.gitlab/merge_request_templates/Default.md). Consulte a skill [gitlab-workflow](.agents/skills/gitlab-workflow/SKILL.md) para detalhes do fluxo.

</details>

<details>
<summary>Organização das branches</summary>

As branches devem representar a finalidade da alteração e, quando disponível, sua referência de acompanhamento.

O padrão de nomenclatura adotado é:

```text
<tipo>/<referência>-<descrição>
```

Utilize o IID da issue em branches de trabalho vinculadas ao backlog e o IID da milestone no padrão `milestone/<IID>-<slug>`. Use descrições curtas em ASCII, minúsculas e separadas por hífen. Para branches de release, utilize `release/vMAJOR.MINOR.PATCH` somente após definir a versão.

| Tipo | Finalidade |
| --- | --- |
| `feature/` | Desenvolvimento de novas funcionalidades ou evolução das existentes. |
| `bugfix/` | Correção de comportamentos incorretos. |
| `hotfix/` | Correção urgente de problemas em versões disponibilizadas. |
| `milestone/` | Integração temporária das issues de um incremento funcional. |
| `release/` | Composição ou estabilização opcional de uma versão definida. |
| `refactor/` | Reestruturação do código sem alteração intencional de comportamento. |
| `test/` | Evolução dos testes e dos mecanismos de qualidade. |
| `docs/` | Criação ou manutenção da documentação. |
| `chore/` | Manutenção de configurações, dependências e recursos de desenvolvimento. |

Exemplos:

```text
feature/123-filtro-de-logs
bugfix/124-corrige-periodo
hotfix/125-corrige-coleta
refactor/126-organiza-providers
test/127-amplia-cenarios-de-validacao
docs/128-melhora-onboarding
chore/129-atualiza-dependencias
milestone/11-host-local
release/v1.2.0
```

Mantenha cada branch concentrada em uma finalidade. As branches de issue partem da milestone correspondente e retornam a ela por MR. Milestones partem da main e podem ser promovidas individualmente ou agrupadas em release. Hotfixes partem da main e retornam à main. Sincronizações e promoções ocorrem por MR, com merge humano e preservação da ancestralidade; não faça push direto nas branches protegidas de integração ou estabilidade. Consulte a [matriz de destinos](.agents/skills/gitlab-workflow/references/development.md#branches-e-destinos).

A adoção operacional desse fluxo depende da homologação das regras de CI/CD e das proteções correspondentes. Durante a transição, preserve as MRs abertas e não integre por destinos incompatíveis.

</details>

<details>
<summary>Padrão de commits</summary>

O projeto utiliza [Conventional Commits](https://www.conventionalcommits.org/pt-br/v1.0.0/) para manter um histórico de alterações consistente e compreensível.

```text
<tipo>(<escopo>): <descrição>
```

O escopo é opcional e deve identificar a área afetada pela alteração.

| Tipo | Finalidade |
| --- | --- |
| `feat` | Introdução ou evolução de uma funcionalidade. |
| `fix` | Correção de um comportamento incorreto. |
| `refactor` | Reestruturação interna do código. |
| `test` | Criação ou manutenção de testes. |
| `docs` | Alteração da documentação. |
| `perf` | Melhoria de desempenho. |
| `build` | Alteração do processo de compilação ou empacotamento. |
| `ci` | Alteração dos processos de integração e entrega contínua. |
| `chore` | Manutenção geral do projeto. |
| `style` | Alteração de formatação sem mudança de comportamento. |

Exemplos:

```text
feat(logs): adiciona filtro por categoria
fix(config): corrige resolução do contexto
refactor(core): simplifica processamento de arquivos
test(inventory): cobre vínculos inválidos
docs(readme): melhora orientações de desenvolvimento
ci(test): otimiza execução dos testes
chore(deps): atualiza dependências
```

Utilize descrições objetivas em português brasileiro, iniciadas por um verbo no presente.

Cada commit deve representar uma alteração coerente, evitando mensagens genéricas ou alterações sem relação entre si.

Alterações incompatíveis devem ser identificadas com `!` após o tipo ou escopo, ou com o rodapé `BREAKING CHANGE:`, conforme Conventional Commits.

</details>

<details>
<summary>Merge requests e revisão de código</summary>

A merge request deve fornecer informações suficientes para compreender, revisar e validar a alteração proposta.

Sua descrição deve apresentar, quando aplicável:

- Objetivo e contexto da alteração.
- Principais mudanças realizadas.
- Evidências das verificações executadas.
- Impactos, riscos e alterações incompatíveis.
- Referências às demandas relacionadas.

Antes da integração, verifique se:

- [ ] A alteração atende à necessidade identificada.
- [ ] O código respeita as convenções arquiteturais e de implementação.
- [ ] Os testes foram atualizados e as verificações aplicáveis foram executadas.
- [ ] A documentação permanece alinhada ao comportamento da aplicação.
- [ ] Não existem credenciais, informações sensíveis ou artefatos indevidos.
- [ ] Os commits representam alterações coerentes.
- [ ] Os jobs obrigatórios aplicáveis da pipeline foram concluídos com sucesso.

A revisão deve considerar a correção do comportamento, a simplicidade da solução, a legibilidade, a segurança e a manutenção futura.

</details>

<details>
<summary>Segurança e responsabilidade</summary>

O desenvolvimento deve preservar a confidencialidade das informações e a integridade dos ambientes utilizados.

- Não versione credenciais, tokens, chaves privadas, inventários locais ou logs reais.
- Utilize dados fictícios e fixtures sintéticas nos testes e exemplos.
- Não exponha informações sensíveis em mensagens, relatórios ou artefatos.
- Preserve as autorizações, as validações e os limites operacionais existentes.
- Avalie os impactos de novas dependências e integrações.
- Não contorne verificações de segurança ou qualidade para concluir uma alteração.

Consulte o guia de [segurança](docs/guide/security.md) para conhecer as orientações relacionadas à utilização do produto.

</details>
