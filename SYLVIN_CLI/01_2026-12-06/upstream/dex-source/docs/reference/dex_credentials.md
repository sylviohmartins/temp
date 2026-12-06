# dex credentials

Guarda e verifica credenciais no cofre do Linux

## Ajuda no terminal

Esta é a saída de `dex credentials --help`, sem cores.

```text
Dex CLI • Developer Experience v0.1.1

  dex credentials  Guarda e verifica credenciais no cofre do Linux

COMANDOS
  dex credentials remove <ref> [flags]   Remove uma credencial do cofre
  dex credentials set <ref>              Armazena senha no cofre sem gravá-la no YAML
  dex credentials status <ref>           Verifica se a referência existe, sem mostrar o valor

OPÇÕES
  --json                                 Emite saída estruturada (NDJSON nas pesquisas)
  --no-input                             Desativa prompts interativos
  --verbose                              Inclui detalhes técnicos
  --help                                 Mostra a ajuda

  dex credentials <comando> --help para detalhes
```

## Comandos

| Comando | Finalidade |
| --- | --- |
| [`dex credentials remove`](dex_credentials_remove.md) | Remove uma credencial do cofre |
| [`dex credentials set`](dex_credentials_set.md) | Armazena senha no cofre sem gravá-la no YAML |
| [`dex credentials status`](dex_credentials_status.md) | Verifica se a referência existe, sem mostrar o valor |

[Voltar para `dex`](dex.md).
