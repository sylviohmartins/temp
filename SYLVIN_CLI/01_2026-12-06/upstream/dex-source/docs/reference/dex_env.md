# dex env

Seleciona ambientes e contextos

## Ajuda no terminal

Esta é a saída de `dex env --help`, sem cores.

```text
Dex CLI • Developer Experience v0.1.1

  dex env  Seleciona ambientes e contextos

COMANDOS
  dex env list                     Lista os contextos cadastrados
  dex env show [name]              Exibe os detalhes do contexto ativo ou informado
  dex env use [name]               Seleciona um contexto para os próximos comandos

OPÇÕES
  --json                           Emite saída estruturada (NDJSON nas pesquisas)
  --no-input                       Desativa prompts interativos
  --verbose                        Inclui detalhes técnicos
  --help                           Mostra a ajuda

  dex env <comando> --help para detalhes
```

## Comandos

| Comando | Finalidade |
| --- | --- |
| [`dex env list`](dex_env_list.md) | Lista os contextos cadastrados |
| [`dex env show`](dex_env_show.md) | Exibe os detalhes do contexto ativo ou informado |
| [`dex env use`](dex_env_use.md) | Seleciona um contexto para os próximos comandos |

[Voltar para `dex`](dex.md).
