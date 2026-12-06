# Go idiomático

## Pacotes e nomes

- Organize pacotes e arquivos por responsabilidade coesa, não por tipo, método ou quantidade de linhas.
- Use nomes curtos e claros no ponto de chamada. Evite pacotes genéricos como utils, helpers, common e manager sem responsabilidade concreta.
- Preserve siglas idiomáticas: ID, URL, HTTP, JSON.
- Preserve dependências acíclicas; agrupe imports da biblioteca padrão, dependências externas e módulo conforme a convenção do projeto. Use aliases quando melhorarem clareza ou resolverem colisões.
- Restrinja exportações ao contrato necessário. Comentários de declarações exportadas começam pelo identificador e explicam seu contrato.
- Use `internal/` quando a API não deve ser importada por consumidores externos ao escopo permitido pelo Go.

## Organização e legibilidade

- Siga a ordem de declarações adotada pelo projeto. Quando houver uma convenção explícita de leitura, mantenha `package`, imports, `type`, `const`, `var`, funções e métodos exportados, depois os não exportados. Não intercale tipos ou constantes com funções. Dentro de cada categoria, agrupe exportados antes dos privados quando isso não alterar a inicialização, a semântica ou diretivas. Preserve comentários associados; arquivos gerados e testes podem ter convenções próprias.
- Separe etapas e grupos de instruções com uma linha em branco quando mudarem de responsabilidade: preparação, validação, operação, interpretação e retorno. Mantenha instruções estreitamente relacionadas juntas, particularmente uma atribuição e a verificação imediata do erro. Evite blocos densos, espaços decorativos ou uma linha em branco entre cada instrução.
- Revise a leitura do diff completo, não apenas a compilação. `gofmt` padroniza a sintaxe e a indentação, mas não garante a ordem das declarações ou a separação semântica de blocos.
- Se o projeto adotar linters de espaçamento e ordem, utilize as tarefas oficiais e respeite sua configuração. Não aplique correções globais ou altere ordem de inicialização automaticamente sem avaliar os impactos.

## APIs

- Prefira tipos concretos, composição e interfaces pequenas próximas aos consumidores quando houver necessidade real.
- Reutilize contratos padrão como `io.Reader`, `io.Writer`, `fs.FS` e `http.RoundTripper`.
- Preserve zero values úteis; use construtores para estabelecer invariantes quando necessário.
- Prefira parâmetros tipados, structs de opções coesas e valores explícitos a booleanos posicionais ambíguos ou mapas genéricos.
- Evite estado global mutável e inicialização implícita sem justificativa.

## Reutilização

Diferencie consulta, validação, transformação e efeito pelos nomes e contratos. Compartilhe responsabilidades semanticamente coesas, no menor escopo adequado. Quando houver múltiplas interfaces, mantenha contratos tipados na capacidade consumida; preserve o estado de interação nos adaptadores. Evite wrappers triviais, abstrações antecipadas e mudanças incompatíveis incidentais.

## Referências

- [Effective Go](https://go.dev/doc/effective_go)
- [Package names](https://go.dev/blog/package-names)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
