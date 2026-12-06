# Primeiro uso

Você pode conhecer o Dex sem configurar nada. Para executar operações que dependem de projetos, ambientes ou servidores, prepare um inventário local.

## 1. Conheça os comandos

Depois da [Instalação](/guide/installation), execute:

```bash
dex --help
dex config --help
dex env --help
```

A ajuda apresenta os grupos de comandos e suas opções. Se o executável não estiver no `PATH`, use `./bin/dex` a partir da raiz do repositório.

## 2. Crie seu inventário

O inventário informa quais projetos e ambientes o Dex pode utilizar. Para criar os arquivos iniciais da organização:

```bash
dex config init exemplo --label "Organização de exemplo"
dex config path
```

Por padrão, os arquivos ficam em `~/.config/dex/orgs/exemplo/`. O comando `config path` informa o local utilizado.

::: details Prefere manter o inventário no diretório do projeto?
Na raiz do repositório, defina a pasta **antes** de executar `config init`:

```bash
export DEX_ORGS_DIR="$PWD/config/orgs"
dex config init exemplo --label "Organização de exemplo"
```

O diretório `config/orgs/` contém configurações locais e está no `.gitignore`.
:::

## 3. Complete e valide

O `config init` cria a estrutura inicial, mas **não cadastra automaticamente projetos, ambientes ou recursos**.

Consulte o guia de [Inventário](/guide/organizations) para preencher `projects.yaml`, `environments.yaml` e `contexts.yaml`. Para operações de logs, adicione `resources.yaml`, `connections.yaml` e um `log_binding` que autorize a origem. Depois, valide:

```bash
dex config validate
```

Se houver dados ausentes ou inconsistentes, ajuste os arquivos indicados e valide novamente antes de continuar.

## 4. Experimente uma operação

Com projeto, ambiente e uma origem de logs autorizada por `log_binding`, você pode testar uma prévia:

```bash
dex logs list --project app --env development --dry-run --no-input
```

Substitua `app` e `development` pelos identificadores do seu inventário.

::: info O que a prévia verifica?
Nesse comando, `--dry-run` lê apenas a configuração local. Ele **não** conecta a servidores nem confirma se há arquivos disponíveis.
:::

## Próximos passos

Consulte os [guias práticos](/guide/) para escolher uma tarefa ou a [Referência CLI](/reference/) para encontrar a sintaxe exata. Quando precisar de acesso remoto, veja também [Credenciais](/guide/credentials).
