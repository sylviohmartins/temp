# dex logs list

Lista arquivos e metadados dos servidores

## Descrição

Lista logs remotos e seus metadados sem baixar os arquivos completos. Para servidores WAS, separa logs de aplicação, JVM, FFDC e nodeagent por projeto. Com --last/--since, inspeciona até 64 KiB por log SFTP para reconhecer o período dos eventos; datas desconhecidas não excluem arquivos. Use --dry-run para consultar apenas as fontes configuradas.

## Uso

```text
dex logs list [flags]
```

## Exemplos

```bash
dex logs list --project app --server 192.0.2.10
dex logs list --project app --env development --max-results 100
dex logs list --project app --env development --dry-run --no-input
```

## Opções

| Opção | Descrição |
| --- | --- |
| `--allow-insecure` | Autoriza FTP sem TLS fora de produção, se permitido no inventário |
| `--category` | Fonte WAS: all, app, jvm, ffdc ou nodeagent (padrão: all) |
| `--demo-progress` | Demonstra os spinners das verificações locais com --dry-run |
| `--depth` | Níveis de subdiretórios (padrão: 1) |
| `--dry-run` | Mostra somente as fontes, sem conexões remotas |
| `--env` | Ambiente para consultar todos os servidores (opcional com --server) |
| `--format` | Formato: table, json, csv, md (padrão: table) |
| `--last` | Eventos registrados no período: 30m, 1h, 7d |
| `--max-results` | Limite total de entradas (1 a 2000) (padrão: 200) |
| `--name` | Filtra nomes de arquivos por expressão regular (RE2) |
| `--path` | Lista apenas um caminho permitido pelo inventário |
| `--project` | Projeto cadastrado |
| `--server` | IP ou ID do servidor; identifica automaticamente o ambiente |
| `--since` | Eventos desde a data RFC3339, com fuso |
| `--until` | Eventos até a data RFC3339, com fuso |
| `--help` | Mostra a ajuda |

## Opções herdadas

| Opção | Descrição |
| --- | --- |
| `--json` | Emite saída estruturada (NDJSON nas pesquisas) |
| `--no-input` | Desativa prompts interativos |
| `--verbose` | Inclui detalhes técnicos |

## Veja também

- [dex logs](dex_logs.md) — Consultar, coletar e analisar logs de aplicações

