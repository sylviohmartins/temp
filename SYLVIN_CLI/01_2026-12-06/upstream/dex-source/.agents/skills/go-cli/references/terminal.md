# Experiência no terminal

## Princípios

- Comunique ação, contexto, andamento, resultado e falhas sem redundâncias.
- Utilize os componentes e a identidade visual adotados pelo projeto.
- Apresente somente etapas efetivamente realizadas e resultados verificáveis.
- Utilize durações reais quando relevantes; não introduza atrasos artificiais no fluxo operacional.
- Não dependa exclusivamente de cores para distinguir estados.

## Composição da saída

Quando adequado, organize a apresentação humana em três blocos:

1. Ação e contexto, acompanhados das etapas relevantes.
2. Sumário, plano, dados ou interação.
3. Resultado verificável.

Omita blocos desnecessários. A interação pode se intercalar com etapas sem repetir o cabeçalho.

- Campos alinhados para informações de um objeto.
- Tabelas para coleções comparáveis.
- Agrupamentos para resultados de diferentes contextos.
- Detalhes adicionais no modo verbose quando apropriado.

Na criação, destaque o objeto criado; na atualização, as diferenças; na remoção, o alcance; na consulta, os dados encontrados; na prévia, os efeitos planejados.

## Estados

| Estado | Comportamento |
| --- | --- |
| Em andamento | Indicador transitório quando houver trabalho efetivo e suporte do terminal. |
| Concluído | Confirmação após evidência do resultado. |
| Atenção | Limitação ou risco relevante. |
| Falha | Etapa afetada, causa e orientação quando disponível. |
| Cancelado | Interrupção sem conclusão fictícia. |
| Vazio | Ausência de resultados, com contexto útil. |
| Sem alterações | Operação concluída sem modificar o estado existente. |

Mantenha estados concluídos estáveis. Preserve informações válidas e pendências em falhas parciais.

## Interação

- Solicite somente informações necessárias à operação.
- Resolva relacionamentos conhecidos sem exigir parâmetros redundantes.
- Apresente escolhas semanticamente claras e contextualizadas.
- Diferencie placeholder, sugestão, default e valor selecionado.
- Utilize busca ou filtros em listas extensas quando necessário.
- Confirme efeitos relevantes conforme a política, sem escolhas de risco implícitas.
- Suspenda animações durante formulários.
- Preserve a possibilidade de cancelamento.

## TTY e automação

- Detecte separadamente as capacidades de entrada e saída do terminal.
- Não abra prompts quando o modo selecionado não permitir interação.
- Respeite NO_COLOR para desativação de cores e as convenções adicionais do projeto.
- Evite sequências de controle e animações em saídas incompatíveis.
- Preserve stdout para dados e resultados previstos pelo contrato.
- Encaminhe diagnósticos a stderr quando apropriado.
- Não misture mensagens humanas com JSON, NDJSON, CSV ou outras saídas estruturadas.
- Preserve códigos de saída coerentes com sucesso, falha e cancelamento.

## Legibilidade

Evite truncar informações necessárias à identificação ou recuperação. Mantenha valores exatos em saídas estruturadas quando exigidos pelo contrato. Distinga base decimal e binária nas unidades. Preserve legibilidade em diferentes larguras. Não exponha segredos em mensagens, prompts, tabelas ou diagnósticos.

## Referências

- [Command Line Interface Guidelines](https://clig.dev/)
- [NO_COLOR](https://no-color.org/)
