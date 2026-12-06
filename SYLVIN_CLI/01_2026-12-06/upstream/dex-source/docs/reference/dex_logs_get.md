# dex logs get

Coleta arquivos ou eventos dos logs

## Descrição

Coleta logs remotos em fluxo, preservando a origem. O modo events filtra eventos pelo horário registrado; files transfere os arquivos completos que podem conter o período. --archive raw gera arquivos individuais; --archive zip produz um único pacote compactado, sem staging de logs. --dry-run consulta somente o inventário.

## Uso

```text
dex logs get [flags]
```

## Exemplos

```bash
dex logs get --project app --server 192.0.2.10 --last 1h --output ./coletas
dex logs get --project app --env development --last 7d --search ERROR --output ./coletas
dex logs get --project app --env development --last 1d --mode files --output ./coletas
dex logs get --project app --env development --last 1h --archive zip --output ./coletas
dex logs get --project app --env development --last 1h --dry-run --no-input
```

## Opções

| Opção | Descrição |
| --- | --- |
| `--allow-insecure` | Autoriza FTP sem TLS fora de produção, se permitido no inventário |
| `--archive` | Formato de publicação: raw (arquivos individuais) ou zip (pacote compactado) (padrão: raw) |
| `--category` | Categoria WAS: all, app, jvm, ffdc ou nodeagent (padrão: all) |
| `--depth` | Níveis de subpastas para descoberta (0 a 3) (padrão: 1) |
| `--dry-run` | Prévia offline sem conexão ou gravação |
| `--env` | Ambiente para consultar todos os servidores (opcional com --server) |
| `--format` | Saída: table, json, csv ou md (padrão: table) |
| `--last` | Intervalo relativo: 30m, 1h, 1d ou 7d |
| `--level` | Nível do evento: error, warn, info, debug ou trace |
| `--max-file-size` | Tamanho máximo por arquivo (base 1024): 100mb ou 1gib (padrão: 512mb) |
| `--max-files` | Limite de arquivos candidatos (1 a 2000) (padrão: 200) |
| `--max-size` | Volume máximo gravado (base 1024): 500kib, 50mib ou 1gib (padrão: 1gb) |
| `--mode` | Conteúdo coletado: events (eventos filtrados) ou files (arquivos completos) (padrão: events) |
| `--name` | Filtra o nome do arquivo por regex RE2 |
| `--output` | Pasta local ou IP:/pasta SFTP (padrão: diretório temporário privado) |
| `--project` | Projeto cadastrado |
| `--search` | Termo literal no conteúdo do evento (sem distinguir caixa) |
| `--server` | IP ou ID do servidor; identifica automaticamente o ambiente |
| `--since` | Início em RFC3339 com fuso |
| `--to` | Servidor de destino (reservado; envio remoto ainda indisponível) |
| `--until` | Fim em RFC3339 com fuso |
| `--help` | Mostra a ajuda |

## Opções herdadas

| Opção | Descrição |
| --- | --- |
| `--json` | Emite saída estruturada (NDJSON nas pesquisas) |
| `--no-input` | Desativa prompts interativos |
| `--verbose` | Inclui detalhes técnicos |

## Veja também

- [dex logs](dex_logs.md) — Consultar, coletar e analisar logs de aplicações

