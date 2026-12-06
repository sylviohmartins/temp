# Comandos e execução

## Interface pública

- Utilize namespaces e comandos com nomes curtos, previsíveis e semanticamente distintos.
- Prefira substantivos para grupos de domínio e verbos para operações quando adequado.
- Diferencie listagem (list), consulta (get), validação (validate), diagnóstico (check), inspeção (inspect), planejamento e execução.
- Preserve aliases, argumentos, opções, defaults, formatos e códigos de saída existentes.
- Mantenha ajuda e exemplos coerentes com as capacidades implementadas.

## Cobra

- Utilize Cobra para argumentos, flags, ajuda e composição da árvore quando for a biblioteca adotada.
- Use `RunE` em operações que podem falhar.
- Delegue validações semânticas, pré-requisitos e operações complexas a responsabilidades apropriadas.
- Propague o contexto de execução às operações canceláveis.
- Mantenha ajuda acessível sem credenciais, rede ou efeitos operacionais.
- Utilize flags persistentes somente para opções efetivamente compartilhadas.

## Ciclo operacional

1. Interpretar e validar entradas.
2. Resolver contexto, capacidades, autorizações e pré-requisitos.
3. Apresentar plano, alcance e riscos quando aplicável.
4. Obter confirmação conforme a política.
5. Executar com controle de limites e cancelamento.
6. Comunicar resultado, falhas e efeitos parciais.

Adapte a sequência à operação. Consultas necessárias ao planejamento devem respeitar as autorizações e a política da prévia.

## Opções e modos

| Opção convencional | Contrato |
| --- | --- |
| `--help` | Exibe ajuda sem executar a operação. |
| `--dry-run` | Não produz os efeitos planejados; documente consultas e registros permitidos. |
| `--no-input` | Desativa interação, sem conceder autorização ou consentimento. |
| `--yes` | Registra aceite explícito somente quando permitido pela política. |
| `--verbose` | Amplia diagnósticos sem expor informações sensíveis. |
| `--json` / `--format` | Preserva o contrato da saída estruturada. |
| `--output` | Define destino e comportamento de publicação. |

Não introduza opções que não correspondam a capacidades reais.

## Efeitos e verificação

- Valide permissões e pré-condições antes de mutações.
- Busque idempotência quando tecnicamente possível.
- Diferencie estimativas, tentativas e resultados confirmados.
- Preserve resultados válidos em falhas parciais conforme o contrato.
- Teste entradas inválidas, ajuda, ausência de interação, códigos de saída, cancelamento e efeitos autorizados.
- Mantenha modos demonstrativos separados da execução real.

## Referências oficiais

- [Cobra Commands](https://cobra.dev/docs/how-to-guides/working-with-commands/)
- [Cobra Flags](https://cobra.dev/docs/how-to-guides/working-with-flags/)
