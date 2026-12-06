# dex logs search

Pesquisa texto ou regex em logs locais (inclusive .gz)

## Uso

```text
dex logs search [flags]
```

## Exemplos

```bash
dex logs search --path ./logs --query '31764866876'
  dex logs search -p ./logs -q 'timeout|failed' --regex --ignore-case
```

## Opções

| Opção | Descrição |
| --- | --- |
| `--ignore-case, -i` | Ignora maiúsculas e minúsculas |
| `--max-results` | Número máximo de resultados (padrão: 1000) |
| `--path, -p` | Arquivo ou diretório local |
| `--query, -q` | Texto ou expressão a localizar |
| `--regex` | Interpreta query como expressão regular RE2 |
| `--help` | Mostra a ajuda |

## Opções herdadas

| Opção | Descrição |
| --- | --- |
| `--json` | Emite saída estruturada (NDJSON nas pesquisas) |
| `--no-input` | Desativa prompts interativos |
| `--verbose` | Inclui detalhes técnicos |

## Veja também

- [dex logs](dex_logs.md) — Consultar, coletar e analisar logs de aplicações

