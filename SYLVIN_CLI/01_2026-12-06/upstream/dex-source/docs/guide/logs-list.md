# Listar arquivos

Use `dex logs list` para descobrir arquivos de log em servidores autorizados sem baixar seu conteúdo completo. É possível consultar uma fonte específica ou todos os servidores de um ambiente.

## Comece pela prévia

```bash
dex logs list --project app --env development \
  --dry-run --no-input
```

::: tip Prévia local
Com `--dry-run`, o Dex consulta as fontes cadastradas e os filtros informados. Não verifica a conexão, a autenticação ou os arquivos existentes no servidor.
:::

## Consulte os servidores

Para listar os arquivos de uma fonte específica, use `--server`. Para consultar as fontes de um ambiente, use `--env`.

```bash
# Um servidor cadastrado.
dex logs list --project app --server 192.0.2.10

# Todos os servidores do ambiente.
dex logs list --project app --env development
```

`app` e `development` são valores de exemplo. O endereço `192.0.2.10` é reservado para documentação; substitua-o pelo identificador ou endereço cadastrado no [Inventário](/guide/organizations).

## Refine a listagem

Você pode combinar filtros de categoria, nome, pasta e período.

**Por categoria e nome:**

```bash
dex logs list --project app --env development \
  --category jvm --name 'SystemOut\.log$'
```

**Por intervalo de datas:**

```bash
dex logs list --project app --env development \
  --category ffdc \
  --since 2026-11-17T00:00:00-03:00 \
  --until 2026-11-20T00:00:00-03:00
```

O filtro `--name` usa uma expressão regular RE2 no nome do arquivo, sem diferenciar maiúsculas de minúsculas. Os filtros selecionam arquivos; **não pesquisam o conteúdo dos logs**.

Para um intervalo relativo, utilize `--last 1h` ou `--last 7d` no lugar de `--since` e `--until`.

## Entenda o resultado

A listagem apresenta as fontes consultadas e os metadados encontrados. Os resultados são identificados por servidor, inclusive quando não há correspondências.

Em servidores SFTP, ao filtrar por período, o Dex examina amostras limitadas do início e do fim dos arquivos. Isso ajuda a identificar candidatos, mas não garante que todos os eventos estejam no intervalo informado.

::: details Filtros e limites adicionais
- `--path` restringe a consulta a uma pasta sob uma raiz autorizada.
- `--category` permite `all`, `app`, `jvm`, `ffdc` e `nodeagent`. As categorias específicas dependem do perfil WAS configurado.
- `--depth` define a profundidade de descoberta de 0 a 3; o padrão é 1.
- `--max-results` limita a 1–2.000 entradas; o padrão é 200.
- `--format` aceita `table`, `json`, `csv` ou `md` para leitura e automação.

Datas ambíguas não excluem automaticamente um arquivo. Se o limite de resultados for atingido, a saída indica que a consulta está incompleta.
:::

## Acesso e próximos passos

A consulta remota exige um **`log_binding` que autorize `list`**, uma origem de arquivos e uma conexão compatível. O Dex consulta apenas os caminhos declarados em `sources[].roots`.

Em SSH/SFTP, confirme a identidade do servidor em `~/.ssh/known_hosts`. Fontes de plataforma ou observabilidade só podem ser consultadas quando houver um adapter implementado.

Se precisar de autenticação por senha, consulte [Credenciais](/guide/credentials). Para todas as flags, veja a [referência de `dex logs list`](/reference/dex_logs_list).

Depois de identificar os arquivos, você pode [coletar logs](/guide/logs-get) ou [pesquisar conteúdo já armazenado localmente](/guide/logs-search).
