---
name: go-cli
description: Orienta o projeto, a implementação e a evolução de CLIs em Go, incluindo arquitetura de comandos, Cobra, providers, configuração declarativa, contratos operacionais e experiência no terminal. Use ao criar, alterar, documentar ou revisar comandos, opções, integrações e interfaces de linha de comando.
---

# Go CLI

Projete CLIs previsíveis, seguras, descobríveis e adequadas tanto à interação humana quanto à automação.

## Princípios

- Defina o contrato do comando antes de sua estrutura.
- Separe interface, orquestração, domínio e integrações conforme a complexidade.
- Controle autorizações, efeitos, limites e cancelamento.
- Apresente somente estados, ações e resultados verificáveis.
- Preserve argumentos, opções, formatos de saída e códigos de retorno.

## Procedimento

1. Consulte as convenções do projeto, os comandos existentes e os contratos afetados.
2. Identifique entradas, contexto, capacidades, efeitos e resultados esperados.
3. Carregue somente as referências pertinentes.
4. Escolha a menor estrutura que preserve responsabilidades e testabilidade.
5. Implemente a operação e os estados relevantes, incluindo falhas e cancelamento.
6. Atualize ajuda, testes e documentação afetados.
7. Execute as verificações aplicáveis e informe limitações.

## Referências

| Assunto | Referência |
| --- | --- |
| Arquitetura, pacotes e responsabilidades | [architecture.md](references/architecture.md) |
| Cobra, argumentos, opções e execução | [commands.md](references/commands.md) |
| Integrações e capacidades externas | [providers.md](references/providers.md) |
| Configuração, contexto e políticas | [configuration.md](references/configuration.md) |
| Apresentação, interação e automação | [terminal.md](references/terminal.md) |
| TUI, App Shell, estado e eventos | [tui.md](references/tui.md) |
| Redação e mensagens | [editorial.md](references/editorial.md) |
| Exemplos de experiências completas | [examples.md](references/examples.md) |

## Critérios de conclusão

- Comandos descobríveis e utilizáveis conforme seus contratos.
- Responsabilidades coesas e dependências acíclicas.
- Operações autorizadas, limitadas, canceláveis e testáveis.
- Saídas humanas consistentes e formatos estruturados preservados.
- Estados, resultados e falhas comunicados com evidências.
- Verificações executadas ou limitações explicitadas.
