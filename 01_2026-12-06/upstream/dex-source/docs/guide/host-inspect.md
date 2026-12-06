# Inspecionar a máquina local

Use `dex host inspect` para investigar lentidão e consumo de recursos na própria máquina Linux. O comando não exige inventário, credenciais ou privilégios elevados.

## Consultar recursos

```bash
dex host inspect
```

O resultado apresenta identificação, sistema, uptime, CPU, memória disponível, capacidade do sistema de arquivos raiz (`/`) e até dez processos classificados por consumo de CPU.

Exemplo ilustrativo:

```console
$ dex host inspect
  ● Inspecionando host · local
    ✓ Host identificado
    ✓ Sistema consultado
    ✓ Recursos medidos

    Host           workstation
    Sistema        Linux · amd64
    Uptime         12 dias
    CPU            18% · 8 núcleos · amostra de 1 s
    Memória        5,8 GiB disponíveis / 16 GiB
    Armazenamento  72 GiB livres / 100 GiB · /

    Processos · Top 10 por CPU
    ┌────────┬──────────────┬─────────┬───────────┐
    │  PID   │  Processo    │  CPU    │  Memória  │
    ├────────┼──────────────┼─────────┼───────────┤
    │  2841  │  antivirusd  │  86,4%  │  1,2 GiB  │
    │  1357  │  java        │  42,1%  │  3,8 GiB  │
    └────────┴──────────────┴─────────┴───────────┘

  ✓ Inspeção concluída com sucesso  1.0s
```

A utilização global de CPU representa o percentual do tempo total das CPUs lógicas. Na tabela, 100% equivale aproximadamente ao uso integral de uma CPU lógica; processos multithread podem ultrapassar esse valor. As medições usam diferenças entre contadores do kernel, com intervalo nominal de um segundo. A memória dos processos corresponde à memória residente (RSS), não aos argumentos de execução. Processos iniciados ou encerrados durante a coleta podem não aparecer.

A capacidade disponível do sistema de arquivos considera o espaço acessível sem privilégios. A inspeção não modifica recursos do sistema.

## Saída estruturada

```bash
dex host inspect --json
```

O JSON preserva valores numéricos em bytes, segundos e percentuais, além do estado de cada informação. Uma leitura indisponível é diferente de um valor observado igual a zero.

Na saída textual, a conclusão indica sucesso ou alerta e informa o tempo total da inspeção. Falhas parciais são informadas no resultado; os dados obtidos permanecem disponíveis e o comando retorna código de saída diferente de zero. O cancelamento interrompe a inspeção.

Consulte a [referência do comando](/reference/dex_host_inspect) para a sintaxe disponível.
