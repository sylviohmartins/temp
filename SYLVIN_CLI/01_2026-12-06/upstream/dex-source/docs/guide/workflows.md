# Ciclo de engenharia

O Dex foi pensado para apoiar tarefas recorrentes ao longo do desenvolvimento de software, independentemente da stack ou do ambiente. Cada operação deve poder ser reutilizada com o contexto adequado.

## O ciclo de engenharia

Quatro áreas orientam a evolução do produto:

- **Preparar:** configurar ferramentas, ambientes, serviços e acessos para trabalhar em um projeto.
- **Desenvolver:** verificar padrões de qualidade e arquitetura, revisar mudanças e compreender o código.
- **Entregar:** preparar repositórios, acompanhar pipelines, organizar releases e executar deploys autorizados.
- **Operar:** verificar disponibilidade, inspecionar recursos e reunir evidências para diagnosticar problemas.

Essas áreas descrevem **a visão do Dex**. Não significam que todas as operações já estejam implementadas.

## Contextos diferentes

A mesma verificação de disponibilidade pode consultar um endpoint HTTP, um WSDL ou uma rota de versão. O objetivo não muda; o modo de verificar depende da aplicação.

Outras tarefas seguem a mesma lógica. Um repositório pode exigir regras de proteção diferentes; um deploy pode envolver plataformas e aprovações distintas; uma revisão de código precisa respeitar a arquitetura existente.

O Dex busca manter a **tarefa** separada das particularidades de **onde e como executá-la**.

## Como o Dex se adapta

O comando identifica a ação. Projetos, ambientes e permissões fornecem o contexto necessário para executá-la e interpretar o resultado.

Integrações com diferentes serviços (*providers*) e configurações reutilizáveis (*presets*) fazem parte dessa direção, sem exigir comandos exclusivos para cada organização.

::: info Evolução do produto
Inventário, ambientes, credenciais e operações com logs já existem. Presets genéricos, deploy, configuração de repositórios e verificações de aplicações ainda não devem ser tratados como comandos disponíveis.
:::

## Recursos disponíveis

Para começar a utilizar a CLI, siga a [Instalação](/guide/installation) e o [Primeiro uso](/guide/getting-started). Os [guias práticos](/guide/) explicam tarefas já implementadas; a [Referência CLI](/reference/) apresenta seus comandos e opções.
