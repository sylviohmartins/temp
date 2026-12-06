# Correção funcional

## Contexto da revisão

- Compreenda a finalidade da alteração e os contratos existentes.
- Examine consumidores, dependências e caminhos de execução afetados.
- Compare comportamento anterior e atual quando houver uma mudança.
- Considere requisitos, documentação, código e testes, investigando divergências.
- Não deduza defeitos apenas pelo nome de arquivos, funções ou padrões arquiteturais.

## Comportamento

Investigue, conforme o risco:

- Validação de entradas, valores padrão e condições de fronteira.
- Resultados incorretos, estados inconsistentes e efeitos inesperados.
- Falhas parciais, repetição, idempotência e cancelamento.
- Tratamento de erros e preservação das causas relevantes.
- Limites numéricos, overflow, precisão, timezone e interpretação de dados.
- Compatibilidade de APIs, argumentos, formatos e contratos persistidos.

Em CLIs, considere ajuda, códigos de saída, interação, prévia, confirmação e formatos estruturados. Em integrações, confronte as garantias com os contratos oficiais do sistema externo.

## Recursos e concorrência

- Verifique aquisição, propriedade e liberação dos recursos.
- Examine erros relevantes de fechamento e limpeza.
- Identifique operações que não respeitam cancelamento ou deadlines.
- Investigue condições de corrida, deadlocks e goroutines sem encerramento definido.
- Avalie consumo de memória, processamento e conexões quando houver risco concreto.
- Não recomende otimizações sem evidência ou justificativa técnica.

## Arquitetura

Verifique coesão, dependências e fronteiras estabelecidas pelo projeto. Identifique abstrações que introduzem complexidade sem benefício demonstrável. Diferencie violações arquiteturais de alternativas igualmente válidas. Evite propor refactorings fora do escopo apenas por uniformidade estética.

Ao revisar interfaces de terminal, confirme que as modalidades consomem as mesmas capacidades e não contornam autorização, validação ou auditoria. Investigue bloqueio do loop de eventos, efeitos durante renderização, cancelamento incompleto, mensagens obsoletas e estado sensível compartilhado indevidamente.

## Legibilidade e manutenção

- Revise a ordem de tipos, constantes, variáveis, funções e métodos segundo a convenção do projeto, inclusive exportados antes de privados quando exigido. Preserve inicialização, comentários, diretivas e a organização própria de testes.
- Inspecione o espaçamento entre blocos lógicos: preparação, validação, operação e retorno devem ser identificáveis pela leitura, sem separar atribuições da verificação imediata de erros.
- Verifique a separação visual dos comentários BDD e das fases dos testes. Resultados positivos de formatação, cobertura e mutação não substituem esta revisão.
- Confirme que documentação geral descreve arquitetura e convenções transversais; mantenha contratos e detalhes específicos nos locais previstos pelo projeto. Não transforme o README em registro de implementação de issues.

## Testes

Verifique se os testes representam os contratos afetados. Identifique comportamentos relevantes sem cobertura adequada. Examine asserções, isolamento, determinismo e efeitos observáveis. Para regressões, proponha testes que falhariam diante do comportamento incorreto. Não utilize cobertura como evidência isolada de correção.

## Referências

- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- [Go Code Review Concurrency](https://go.dev/wiki/CodeReviewConcurrency)
- [What to Look For in a Code Review](https://google.github.io/eng-practices/review/reviewer/looking-for.html)
