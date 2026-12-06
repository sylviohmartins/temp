# Coletar logs

O `dex logs get` coleta logs de servidores autorizados sem alterar os arquivos de origem. Você escolhe o conteúdo, o formato de entrega e onde guardar o resultado.

## Escolha o conteúdo

Existem dois modos de coleta:

- **`events` (padrão):** seleciona eventos pelo horário registrado no conteúdo, preservando linhas associadas, como stack traces.
- **`files`:** copia arquivos completos selecionados, inclusive quando contêm eventos fora do período.

Antes da transferência, consulte a prévia local:

```bash
dex logs get --project app --env development \
  --last 1h --dry-run --no-input
```

Para coletar eventos de um servidor cadastrado:

```bash
dex logs get --project app --server 192.0.2.10 \
  --last 1h --category jvm \
  --name 'SystemOut\.log$' --output ./coletas
```

Para copiar arquivos completos:

```bash
dex logs get --project app --env development \
  --last 1d --mode files --output ./coletas
```

Substitua os identificadores do projeto e do ambiente pelos valores do inventário. O endereço `192.0.2.10` é reservado para documentação.

::: warning Antes de coletar
Sem `--dry-run`, o comando pode transferir e gravar arquivos. No terminal interativo, revise o plano apresentado antes de confirmar. `--no-input` apenas desativa perguntas; não transforma a operação em prévia. Se uma política v5 exigir confirmação explícita, a execução não interativa é recusada, em vez de autorizar a coleta silenciosamente.
:::

## Escolha o formato

Por padrão, `--archive raw` mantém os arquivos separados. Para reunir o resultado em um único pacote compactado, utilize `--archive zip`.

```bash
dex logs get --project app --env development \
  --last 6h --archive zip \
  --max-size 200mib --output ./pacotes
```

O ZIP é criado em fluxo, sem uma cópia textual intermediária dos logs. Se nada corresponder aos filtros, o Dex não cria um pacote vazio.

`--archive` controla os arquivos gerados. Já `--format` define a apresentação do resultado no terminal.

## Defina o destino

**Pasta temporária.** Se você não informar `--output`, o Dex cria uma pasta privada no diretório temporário do sistema e mostra o caminho no resultado. Esse local não é indicado para guardar dados permanentemente.

**Pasta local.** Use `--output ./coletas` para salvar os arquivos em um diretório escolhido. O Dex mantém a organização por servidor e não sobrescreve arquivos existentes.

**Servidor SFTP.** Para publicar o resultado em outro servidor autorizado:

```bash
dex logs get --project app --server 192.0.2.10 \
  --last 1h --archive zip \
  --output 192.0.2.20:/dados/logs/coletas
```

O destino deve pertencer à mesma organização e ter um **`transfer_binding` explícito**, que autorize cada origem e os caminhos de leitura e publicação. Para a cópia remota deste comando, é necessário o modo `direct`.

::: details Exemplo de vínculo de publicação SFTP
As referências precisam existir em `resources.yaml` e `connections.yaml` e estar autorizadas pelas políticas do contexto.

```yaml
transfer_bindings:
  - id: copia-app
    scope:
      kind: context
      context_ref: exemplo/app/development
    actions: [copy]
    source:
      resource_ref: host/app-dev
      connection_ref: app-dev-sftp
      read_roots: [/srv/logs/app]
    destination:
      resource_ref: host/backup
      connection_ref: backup-sftp
      publish_roots: [/dados/logs]
    settings:
      mode: direct
```
:::

Os dados passam pela memória da máquina que executa a CLI, **sem arquivo intermediário local**. Isso não é uma conexão direta entre os servidores. A autenticação do destino é independente da origem; a conexão de publicação não concede leitura de logs.

::: details E se a transferência falhar?
Um arquivo parcial pode ficar visível no destino SFTP durante a transferência. Em caso de falha, o Dex tenta removê-lo, conforme a conexão e as permissões disponíveis.

Se um ZIP local já tiver sido publicado, mas a remoção do temporário `.part` falhar, o Dex **preserva o ZIP** e informa o caminho, o tamanho, o SHA-256 e o temporário pendente. O terminal mostra que houve erro após a publicação, sem declarar a coleta concluída.

No modo `--format json` (ou `--json`), uma falha na coleta emite um objeto JSON com `status: "failed"` e `error`. Se o ZIP já existir, o resultado conserva `archive_path`, `archive_sha256` e `written_bytes`; `cleanup_path` identifica o temporário que não pôde ser removido. O comando ainda retorna erro para a automação identificar a falha.

A execução termina no primeiro erro. Arquivos já concluídos permanecem e não há retomada automática.
:::

## Limites e filtros

| Opção | Uso |
| --- | --- |
| `--last`, `--since`, `--until` | Define o período; não combine intervalo relativo e datas absolutas. |
| `--mode` | Escolhe `events` ou `files`. |
| `--archive` | Escolhe arquivos individuais (`raw`) ou pacote `zip`. |
| `--search`, `--level` | Filtra texto ou severidade no modo `events`. |
| `--max-size` | Limita o volume total gravado; padrão de 1 GiB. |
| `--output` | Define a pasta local ou um destino SFTP autorizado. |

::: details Outros limites
- `--max-files`: até 2.000 arquivos candidatos; padrão de 200.
- `--max-file-size`: até 10 GiB por arquivo; padrão de 512 MiB.
- `--max-size`: até 100 GiB no total, sujeito aos controles de segurança.
- `--depth`: pesquisa até 3 níveis de subdiretórios; padrão de 1.
- `--category` e `--name`: filtram fontes WAS e nomes de arquivo antes da coleta.

O Dex aceita formatos como `50mib` e `1gib`. Os formatos antigos `50mb` e `1gb` usam base 1024 por compatibilidade.
:::

## Confira o resultado

O terminal informa os arquivos e eventos processados, o volume gravado e o destino. No modo `events`, os arquivos são processados incrementalmente, inclusive `.gz`. Eventos sem horário confiável são preservados; eventos individuais maiores que 8 MiB geram erro, não truncamento silencioso.

Para coletas locais, mantenha pelo menos 5 GiB de espaço livre além dos dados produzidos. Antes de transferir ou compartilhar logs, confira as permissões e o conteúdo sensível.

Para todas as opções, consulte a [referência de `dex logs get`](/reference/dex_logs_get). Veja também [Listar arquivos](/guide/logs-list), [Pesquisar conteúdo](/guide/logs-search) e [Segurança](/guide/security).
