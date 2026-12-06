# Referência CLI

Consulte a sintaxe e as opções de cada comando do Dex. Os comandos são organizados por **namespace**: primeiro você vê a ajuda geral; depois, a referência de cada ação.

## Começar

[dex --help](/reference/dex) mostra os grupos disponíveis e as opções gerais da ferramenta.

## Contextos e configuração

| Namespace | O que faz |
| --- | --- |
| [`dex config`](/reference/dex_config) | Cria e valida o inventário local. |
| [`dex env`](/reference/dex_env) | Consulta e seleciona ambientes. |
| [`dex credentials`](/reference/dex_credentials) | Gerencia referências de credenciais. |

## Investigação

| Comando | O que faz |
| --- | --- |
| [`dex logs`](/reference/dex_logs) | Apresenta os comandos de investigação de logs. |
| [`dex logs list`](/reference/dex_logs_list) | Consulta arquivos disponíveis em fontes remotas. |
| [`dex logs get`](/reference/dex_logs_get) | Coleta eventos ou arquivos para um destino autorizado. |
| [`dex logs search`](/reference/dex_logs_search) | Pesquisa texto em arquivos locais. |
| [`dex host inspect`](/reference/dex_host_inspect) | Consulta recursos e processos da máquina local. |

## Utilitários

| Namespace | O que faz |
| --- | --- |
| [`dex completion`](/reference/dex_completion) | Gera autocompletar para o terminal. |
| [`dex docs`](/reference/dex_docs) | Gera a referência dos comandos. |

::: tip Prefere começar pelo objetivo?
Os [guias](/guide/) explicam quando usar cada comando. A referência é mais útil quando você já sabe o que quer executar.
:::

::: details Como atualizar esta referência
As páginas técnicas são geradas a partir do Cobra, a mesma fonte usada por `--help`. Após alterar um comando, execute na raiz do repositório:

```bash
mise exec -- sh scripts/build.sh
./bin/dex docs generate --output docs/reference
```

Os guias são revisados manualmente e complementam a referência com contexto e exemplos.
:::
