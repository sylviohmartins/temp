# Padrão editorial — documentação Dex CLI

A documentação do Dex é escrita para desenvolvedores e engenheiros de software que trabalham com projetos, linguagens e plataformas diferentes. Seu objetivo é facilitar tarefas reais, sem parecer a documentação de uma ferramenta limitada a um único domínio.

## Posição do produto

**Dex reúne tarefas recorrentes do ciclo de engenharia de software em uma CLI.**

A narrativa principal acompanha quatro áreas: **Preparar, Desenvolver, Entregar e Operar**. Elas representam o propósito e a evolução do produto; não equivalem a um catálogo de funcionalidades implementadas.

A ideia central é: **a operação é genérica, o contexto é configurável e o resultado é previsível**. O Dex organiza ações; configurações e integrações determinam como executá-las em cada projeto.

Não confundir a identidade do produto com o primeiro namespace implementado. Logs são uma capacidade atual, não a definição do Dex.

## Arquitetura da informação

- **Página inicial:** propósito, ciclo de trabalho e filosofia. Não abrir a apresentação com uma lista de comandos ou telas de logs.
- **Comece por aqui:** Introdução → Instalação → Primeiro uso. A pessoa deve encontrar a ajuda antes de precisar cadastrar servidores.
- **Conheça o Dex:** Como funciona e Ciclo de engenharia aprofundam o modelo de comandos e a visão do produto sem repetir a home.
- **Introdução:** problema que o Dex resolve, público e caminhos para começar.
- **Ciclo de engenharia:** visão abrangente de tarefas presentes e futuras, sem simular comandos.
- **Como funciona:** conceitos de ação, contexto, permissões e resultado, ilustrados com comandos reais.
- **Guias:** necessidades práticas que já podem ser atendidas pela versão atual. Começar pela tarefa, explicar os pré-requisitos, apresentar exemplos executáveis e indicar o resultado.
- **Índice de guias:** preferir links com descrições curtas; reservar tabelas para comparação real de campos, opções ou valores.
- **Referência CLI:** namespaces e flags publicados, gerados a partir do Cobra. Não editar arquivos gerados manualmente.
- **Guias de comandos:** mostre a tarefa e exemplos curtos e copiáveis; reserve tabelas para opções decisivas e a referência gerada para a lista completa de flags. Evite linhas de comando que exijam rolagem horizontal sem necessidade.
- **Desenvolvimento do Dex:** as orientações de arquitetura e desenvolvimento ficam no `README.md` da raiz, fora do site publicado pelo VitePress. Os contratos verificáveis permanecem nos schemas, no código e nos testes. Detalhes de organizações reais permanecem em locais privados ignorados pelo Git.
- **Páginas internas:** apresentar primeiro o contrato ou a responsabilidade; manter árvores de diretórios curtas e colocar detalhes extensos de implementação em `details`, sem esconder pré-requisitos ou informações necessárias para a tarefa.
- **Exemplos de saída:** identificar resultados ilustrativos; não representar versões, duração ou sucesso simulados como evidência de uma execução.

A documentação de contribuidores não deve aparecer na navegação, busca ou build do site público. Remover páginas da sidebar não é suficiente: os arquivos precisam estar fora de `docs/` ou explicitamente excluídos do build.

Uma nova área de produto não exige uma seção vazia na navegação. O guia específico entra quando houver uma funcionalidade real a documentar.

## Linguagem

- Português do Brasil, frases curtas, voz ativa e títulos que orientem a ação.
- Termos técnicos permanecem como são usados no terminal: `namespace`, `--dry-run`, `deploy`, `GitLab`, `SSH`, `JSON`.
- Evitar jargões dispensáveis, marketing exagerado, slogans repetidos, linguagem artificial e promessas de automação total.
- Priorizar efeitos concretos: o que faz, qual contexto precisa e como o resultado aparece.
- Nas páginas públicas, nomear conceitos pelo propósito (`Inventário`, `Ambientes`) em vez de etapas de refactor ou versões internas (`v4`, `v5`). Preservar a versão técnica nos exemplos em que o CLI a exige.
- Usar exemplos genéricos, sem nomes de clientes, IPs internos, segredos ou caminhos privados.

## Linguagem visual e componentes

- A home é uma porta de entrada para documentação técnica, não uma landing page de marketing.
- Mantenha uma hierarquia enxuta: proposta de valor, exemplo real da CLI, ciclo de engenharia, princípio de funcionamento e caminhos para começar.
- Mostre as quatro etapas do ciclo (Preparar, Desenvolver, Entregar, Operar) apenas uma vez na home. Evite cartões com números decorativos e seções que repetem a mesma ideia.
- Blocos de terminal devem refletir a ajuda ou o comportamento de comandos existentes. Se mostrar um recorte, identifique-o como trecho; não simule resultados sem indicação explícita.
- Use corpo de texto e metadados legíveis, contraste em temas claro e escuro e espaçamento que não desperdice a área de leitura.
- Prefira estrutura editorial, divisores e código a caixas e ícones decorativos. Cada padrão visual deve ter uma função.
- Use `code-group` para alternativas equivalentes; apresente etapas de uma jornada em sequência, não em abas.
- Use blocos `bash`, `sh`, `shell` ou `console` para comandos de terminal: recebem o visual escuro do Dex em ambos os temas. Arquivos de configuração e código-fonte (`yaml`, `json`, `go`, `ts` etc.) mantêm o estilo de leitura padrão.
- Em guias, prefira `bash` sem prefixo `$` para preservar o comando copiável. Reserve `console` para exemplos que realmente misturam prompt e saída; não adicione `$` somente por estética.
- Use `tip` para orientações, `info` para contexto e limitações, `warning` para riscos e `details` para aprofundamento opcional.
- Nas páginas de instalação, explique a diferença entre compilar e disponibilizar o executável no `PATH`. No primeiro uso, vincule a configuração ao guia de inventário antes de pedir o preenchimento.
- Mantenha títulos de seção curtos e descritivos para que o índice lateral continue legível.
- Preserve acessibilidade por teclado, busca local, responsividade, âncoras e navegação nativa do VitePress.

## Precisão e manutenção

- Diferenciar **visão do produto** de **comandos disponíveis**. Exemplos futuros não devem parecer comandos executáveis.
- Presets e providers genéricos são direção de arquitetura, não capacidades disponíveis automaticamente.
- Não confundir prévia com execução, verificação com sucesso e erros parciais com conclusão.
- Após mudar a árvore Cobra, regenerar `docs/reference` e revisar as diferenças.
- Antes de publicar, conferir links, busca, build VitePress, tema claro/escuro e apresentação responsiva.
