# dex logs

Consultar, coletar e analisar logs de aplicações

## Ajuda no terminal

Esta é a saída de `dex logs --help`, sem cores.

```text
Dex CLI • Developer Experience v0.1.1

  dex logs  Consultar, coletar e analisar logs de aplicações

COMANDOS
  dex logs get [flags]             Coleta arquivos ou eventos dos logs
  dex logs list [flags]            Lista arquivos e metadados dos servidores
  dex logs search [flags]          Pesquisa texto ou regex em logs locais (inclusive .gz)

OPÇÕES
  --json                           Emite saída estruturada (NDJSON nas pesquisas)
  --no-input                       Desativa prompts interativos
  --verbose                        Inclui detalhes técnicos
  --help                           Mostra a ajuda

  dex logs <comando> --help para detalhes
```

## Comandos

| Comando | Finalidade |
| --- | --- |
| [`dex logs get`](dex_logs_get.md) | Coleta arquivos ou eventos dos logs |
| [`dex logs list`](dex_logs_list.md) | Lista arquivos e metadados dos servidores |
| [`dex logs search`](dex_logs_search.md) | Pesquisa texto ou regex em logs locais (inclusive .gz) |

[Voltar para `dex`](dex.md).
