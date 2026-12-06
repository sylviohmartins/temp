# Arquitetura de CLIs Go

## Responsabilidades

| Responsabilidade | Finalidade |
| --- | --- |
| Comando | Argumentos, opções, ajuda e entrada da execução. |
| Orquestração | Coordenação de pré-requisitos, interação, etapas e resultado. |
| Capacidade | Regras, validações, coordenação e resultados independentes das modalidades de interação. |
| TUI | Navegação, estado, eventos e apresentação das capacidades. |
| Provider | Comunicação e tradução de contratos externos. |
| Domínio compartilhado | Contratos e operações comuns entre consumidores do mesmo domínio. |
| Mecanismos técnicos | Capacidades independentes de domínio, como arquivos, streams e compactação. |

A separação representa responsabilidades, não camadas físicas obrigatórias.

## Organização

Adapte a estrutura às convenções e à complexidade da aplicação. Exemplo ilustrativo:

```text
internal/
├── commands/
│   └── app/
│       ├── command.go
│       └── deploy/
│           ├── command.go
│           ├── options.go
│           ├── preflight.go
│           ├── run.go
│           └── output.go
├── features/
│   └── app/
│       └── deploy/
├── tui/
├── providers/
├── shared/
└── core/
```

| Arquivo | Responsabilidade, quando necessário |
| --- | --- |
| command.go | Registro e entrada do comando. |
| options.go | Entradas tipadas e validações locais. |
| preflight.go | Contexto, autorização e pré-requisitos. |
| run.go | Coordenação do fluxo. |
| output.go | Apresentação de resultados. |
| prompt.go | Interação assistida. |
| plan.go | Planejamento dos efeitos. |
| apply.go | Aplicação das alterações planejadas. |
| Pacote da capacidade | Lógica operacional independente da interface. |

Não crie arquivos ou diretórios apenas para reproduzir essa estrutura.

## Dependências e reutilização

- Mantenha capacidades e providers independentes de Cobra, Huh e bibliotecas de apresentação. Interfaces convertem entradas em contratos tipados e consomem resultados; não repetem regras, autorizações ou auditoria.
- A TUI usa diretamente capacidades compartilhadas, sem executar comandos ou interpretar stdout; utilize um único ciclo operacional e preserve os adaptadores existentes durante migrações.
- Siga a referência de [TUI](tui.md) para composição visual e eventos.
- Realize a composição das dependências em pontos explícitos.
- Não importe outro comando para reutilizar suas regras de negócio.
- Compartilhe contratos no menor escopo que represente sua responsabilidade: comando, namespace ou domínio transversal.
- Mantenha políticas de negócio fora de mecanismos técnicos genéricos.
- Traduza configuração e inventário em parâmetros técnicos nas fronteiras de integração.
- Evite pacotes genéricos, wrappers triviais e interfaces antecipadas.
- Preserve dependências acíclicas.

## Evolução

Novos alvos de tecnologias suportadas devem ser configuráveis quando o contrato permitir. Novas tecnologias exigem implementação, registro e testes das capacidades necessárias. Não introduza engines, plugins ou camadas genéricas sem casos de uso concretos. Preserve contratos públicos e atualize verificações de fronteiras quando uma mudança arquitetural for autorizada.
