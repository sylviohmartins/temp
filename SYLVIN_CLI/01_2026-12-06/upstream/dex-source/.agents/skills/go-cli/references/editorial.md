# Redação de interfaces de linha de comando

## Princípios editoriais

- Utilize o idioma e o vocabulário estabelecidos pelo projeto.
- Prefira frases curtas, naturais, específicas e verificáveis.
- Preserve identificadores, flags, protocolos e valores técnicos.
- Explique o comportamento relevante ao operador, não detalhes internos desnecessários.
- Evite marketing, adjetivos redundantes e jargão gratuito.

## Mensagens por finalidade

| Finalidade | Exemplo |
| --- | --- |
| Ação | Consultando aplicação |
| Etapa | Parâmetros validados |
| Resultado | Versão publicada |
| Ausência | Nenhum arquivo encontrado |
| Prévia | Plano preparado |
| Sem alterações | Configuração já está atualizada |
| Atenção | Limite de resultados atingido |
| Falha | Conexão não estabelecida |

Adapte os exemplos ao efeito realmente executado.

## Semântica

- Diferencie intenção, andamento, conclusão e resultado.
- Relacione a ação inicial ao efeito final.
- Não confunda solicitação enviada com operação concluída.
- Não apresente credenciais localizadas como autenticação validada.
- Não apresente resposta HTTP como prova de saúde além do contrato verificado.
- Registre confirmação humana somente quando realmente ocorrer.
- Identifique o alvo pelo nome, endereço ou identificador mais útil.
- Utilize concordância adequada em contagens e unidades.

## Falhas

Informe a operação ou etapa afetada, a causa relevante e uma próxima ação segura quando disponíveis. Diferencie falhas totais de resultados parciais. Não apresente conclusão positiva quando a operação falhar. Preserve diagnósticos técnicos úteis sem divulgar informações sensíveis.

## Consistência

Evite repetir cabeçalho, etapas e dados no resultado final. Utilize títulos de campos reconhecíveis pelo operador. Não invente etapas para preencher a composição visual nem omita informações necessárias apenas para reduzir texto. Identifique exemplos fictícios como ilustrações, não evidências.
