# dex

Ferramentas para engenharia, DevOps e operações

## Descrição

dex simplifica investigações e operações em diferentes projetos e ambientes.

## Ajuda no terminal

Esta é a saída de `dex --help`, sem cores.

```text
Dex CLI • Developer Experience v0.1.1

COMANDOS PRINCIPAIS
  dex env                          Seleciona ambientes e contextos
  dex host                         Consulta máquinas e recursos
  dex logs                         Consultar, coletar e analisar logs de aplicações

CONFIGURAÇÃO
  dex config                       Gerencia a configuração local
  dex credentials                  Guarda e verifica credenciais no cofre do Linux

UTILITÁRIOS
  dex completion                   Gera scripts de autocompletar para o terminal
  dex docs [flags]                 Gera documentação a partir dos contratos do CLI

OPÇÕES
  --version, -v                    Mostra a versão do Dex CLI
  --json                           Emite saída estruturada (NDJSON nas pesquisas)
  --no-input                       Desativa prompts interativos
  --verbose                        Inclui detalhes técnicos
  --help                           Mostra a ajuda

  dex <comando> --help para detalhes
```

## Comandos

| Comando | Finalidade |
| --- | --- |
| [`dex completion`](dex_completion.md) | Gera scripts de autocompletar para o terminal |
| [`dex config`](dex_config.md) | Gerencia a configuração local |
| [`dex credentials`](dex_credentials.md) | Guarda e verifica credenciais no cofre do Linux |
| [`dex docs`](dex_docs.md) | Gera documentação a partir dos contratos do CLI |
| [`dex env`](dex_env.md) | Seleciona ambientes e contextos |
| [`dex host`](dex_host.md) | Consulta máquinas e recursos |
| [`dex logs`](dex_logs.md) | Consultar, coletar e analisar logs de aplicações |

