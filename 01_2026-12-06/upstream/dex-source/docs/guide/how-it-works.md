# Como funciona

O Dex organiza operações em **comandos, contextos e resultados**. Você escolhe a tarefa, informa os dados necessários e acompanha o que foi executado.

## 1. Escolha uma ação

Os comandos são agrupados por assunto, também chamado de *namespace*. Por exemplo, `config` reúne operações de configuração e `logs` reúne operações com logs.

Consulte as opções diretamente no terminal:

```bash
dex --help
dex config --help
```

O primeiro comando apresenta a CLI; o segundo mostra as ações disponíveis em `config`.

## 2. Informe o contexto

Algumas operações precisam saber qual projeto ou ambiente utilizar. O inventário local relaciona essas informações e, quando necessário, os recursos e vínculos autorizados.

```text
Organização
├── Projeto
├── Ambiente
└── Contexto (projeto + ambiente)
    └── Vínculos autorizados (quando necessários)
```

Com uma origem de logs vinculada ao contexto, você pode utilizá-lo em comandos como:

```bash
dex logs list --project app --env development --dry-run
```

`app` e `development` são exemplos: substitua-os pelos identificadores cadastrados. Veja [Inventário](/guide/organizations) e [Ambientes](/guide/environments).

::: details E os providers e presets?
A visão do Dex é adaptar operações a diferentes serviços e convenções por meio de integrações e configurações reutilizáveis. Esse modelo está em evolução; não pressupõe que já existam presets genéricos para todas as ferramentas.
:::

## 3. Revise a execução

O Dex valida as opções e os requisitos da operação. Comandos que acessam recursos externos precisam respeitar os caminhos autorizados e as permissões configuradas.

::: info Sobre a prévia
Em `dex logs list` e `dex logs get`, a opção `--dry-run` consulta **apenas o inventário local**. Ela não confirma se um servidor está acessível nem se há arquivos disponíveis.
:::

## 4. Confira o resultado

O terminal apresenta o resultado da operação e as informações necessárias para continuar. Quando disponíveis, formatos estruturados permitem integrar os comandos a scripts sem depender da apresentação visual.

Explore os [guias práticos](/guide/) para executar tarefas ou consulte a [Referência CLI](/reference/) para verificar todas as opções.
