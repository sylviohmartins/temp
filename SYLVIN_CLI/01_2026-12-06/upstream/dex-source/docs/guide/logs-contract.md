# Trabalhar com logs

O `dex logs` reúne três tarefas: descobrir arquivos em servidores autorizados, coletar o material necessário e pesquisar conteúdo já armazenado localmente.

## Escolha a operação

- **[Listar arquivos](/guide/logs-list)** — Consulte fontes, nomes, datas e tamanhos sem baixar os logs completos.
- **[Coletar logs](/guide/logs-get)** — Obtenha eventos de um período ou arquivos completos, em uma pasta ou destino SFTP autorizado.
- **[Pesquisar conteúdo](/guide/logs-search)** — Encontre termos e expressões regulares em arquivos locais, inclusive `.gz`.

Cada comando tem uma finalidade. Se você ainda não sabe quais arquivos precisa, comece pela listagem.

## Da descoberta à análise

**1. Confira as fontes.** A prévia consulta apenas o inventário, sem acessar a rede.

```bash
dex logs list --project app --env development \
  --dry-run --no-input
```

**2. Colete o necessário.** Com acesso autorizado, selecione os eventos da última hora e informe onde guardar os arquivos.

```bash
dex logs get --project app --env development \
  --last 1h --output ./coletas
```

**3. Pesquise os resultados.** A pesquisa é local e pode ser feita depois da coleta.

```bash
dex logs search --path ./coletas --query "ERROR"
```

Substitua `app` e `development` pelos identificadores cadastrados no [Inventário](/guide/organizations).

## Antes de executar

- **Prévia:** `--dry-run` em `list` e `get` não verifica conexão nem existência dos arquivos remotos.
- **Período:** a listagem identifica arquivos candidatos; a coleta no modo `events` analisa os eventos dentro do conteúdo.
- **Acesso:** a execução real depende das permissões do inventário e do servidor.
- **Destino:** confira o volume dos logs e onde os resultados serão gravados antes de coletá-los.

::: details Resultados e automação
O terminal apresenta tamanhos em unidades binárias, como KiB, MiB e GiB. As saídas estruturadas preservam valores em bytes quando aplicável.

`--no-input` desativa perguntas, mas não equivale a `--dry-run`. Consulte as opções específicas de cada comando na [Referência CLI](/reference/dex_logs).
:::
