# dex config

Gerencia a configuração local

## Ajuda no terminal

Esta é a saída de `dex config --help`, sem cores.

```text
Dex CLI • Developer Experience v0.1.1

  dex config  Gerencia a configuração local

COMANDOS
  dex config init [org] [flags]    Cria o manifesto e arquivos iniciais de uma organização
  dex config path                  Mostra onde ficam inventários, estado e dados do Dex
  dex config validate              Valida o inventário, suas referências e políticas sem acesso remoto

OPÇÕES
  --json                           Emite saída estruturada (NDJSON nas pesquisas)
  --no-input                       Desativa prompts interativos
  --verbose                        Inclui detalhes técnicos
  --help                           Mostra a ajuda

  dex config <comando> --help para detalhes
```

## Comandos

| Comando | Finalidade |
| --- | --- |
| [`dex config init`](dex_config_init.md) | Cria o manifesto e arquivos iniciais de uma organização |
| [`dex config path`](dex_config_path.md) | Mostra onde ficam inventários, estado e dados do Dex |
| [`dex config validate`](dex_config_validate.md) | Valida o inventário, suas referências e políticas sem acesso remoto |

[Voltar para `dex`](dex.md).
