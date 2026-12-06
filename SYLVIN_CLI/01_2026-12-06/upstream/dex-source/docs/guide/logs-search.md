# Pesquisar conteúdo

Use `dex logs search` para encontrar texto em arquivos **locais**, inclusive arquivos `.gz`. A pesquisa é incremental e não precisa carregar todos os logs na memória.

## Faça uma pesquisa

Para localizar um termo ou identificador:

```bash
dex logs search --path ./logs --query "ERROR"
```

O Dex procura no arquivo ou diretório informado e apresenta as ocorrências com o caminho e o número da linha.

## Refine os resultados

**Expressão regular:** utilize `--regex` para buscar padrões e `--ignore-case` para ignorar diferenças entre maiúsculas e minúsculas.

```bash
dex logs search --path ./logs \
  --query 'timeout|failed' --regex --ignore-case
```

**Arquivo compactado:** a pesquisa também aceita arquivos `.gz` diretamente.

```bash
dex logs search --path ./logs/app.log.gz \
  --query 'request-id-1234' --max-results 100
```

**Saída estruturada:** para scripts, use `--json` com `--no-input`.

```bash
dex logs search --path ./logs --query WARN \
  --json --no-input
```

## Entenda o resultado

Na saída padrão, cada ocorrência inclui arquivo, número de linha e uma prévia do conteúdo. Com `--json`, o Dex emite registros NDJSON do tipo `match` e um registro final `summary`.

- `--max-results` limita a pesquisa; o padrão é 1.000 ocorrências e o máximo é 100.000.
- Cada prévia mostra até 500 bytes. Linhas maiores que 8 MiB não são processadas.
- Links simbólicos fornecidos como entrada são rejeitados; links encontrados dentro de pastas são ignorados.
- Quando o limite é atingido, o resultado informa que a pesquisa foi interrompida.

::: warning Dados sensíveis
Os resultados podem conter dados pessoais, tokens ou outras informações presentes nos logs. Revise o conteúdo antes de copiar ou compartilhar. A auditoria da CLI registra metadados da operação, não as ocorrências encontradas.
:::

Para todas as opções, consulte a [referência de `dex logs search`](/reference/dex_logs_search). Se ainda não tem os arquivos no computador, veja como [listar fontes remotas](/guide/logs-list) ou [coletar logs](/guide/logs-get).
