# SylvIN CLI — especificação de interface v0.1

**Estado:** proposta independente, não adaptação licenciada do DEX. Dados e comandos da demonstração são sintéticos. Não há conexão com sistemas corporativos.

## Identidade
Uma única marca: SylvIN CLI. Binário `sylvin`; interfaces Web Docs, terminal interativo (TUI) e Investigation Center (apresentação PT-BR: Central de investigações). CNAB é um perfil configurável; não aparece no nome do produto. Não inventar sub-marcas para namespaces. Marca laranja `#FF6200` para assinatura; não usar como texto pequeno sobre branco. Evitar fundo preto absoluto onde agrupamento exige contraste: fundo `#0D0D0D`, superfícies `#171717`, `#202020`; tipografia principal `#F5F5F5`, secundária `#B8B8B8`, bordas decorativas `#353535`, borda funcional `#777777`, foco/links dark `#FF894D`. Light: fundo `#FFFFFF`, superfície `#F5F5F5`, texto `#171717`, secundário `#525252`, links/foco `#A63D00`, borda funcional `#777777`. Botão principal laranja `#FF6200` com texto `#171717`; estados com texto/ícone além de cor. Use tokens, não cores locais dispersas. Contraste WCAG 2.2 AA (4,5:1 texto normal; 3:1 grandes e componentes funcionais). Validar todos os estados efetivamente renderizados, não apenas tokens.

## Arquitetura da informação
- Documentação estática: home editorial com propósito, primeiro uso, capacidade/contexto, exemplos curtos reais, busca, guias, referência gerada, segurança, contribuição. Não exibir comando planejado como implementado. Diátaxis: tutorial, how-to, referência, explicação, sem seções vazias por formalismo. Site privado quando houver informações internas.
- Central de investigações: interface dinâmica autenticada com lista/detalhe, histórico, participantes, execuções e evidências, API e ACL por objeto. Não confundir site de documentação com aplicação operacional.
- TUI: lançamento explícito; tela de capacidades/contexto, menu por teclado, busca, preview e progresso real, execução compartilhada com CLI/API. Sem chamadas diretas a providers nem parse da saída de shell; segurança e auditoria no mesmo serviço. `NO_COLOR`, terminal estreito, Unicode, resize, restauração do terminal, cancelamento e saídas máquina sem decoração.

## Referência DEX
A inspeção autorizada identificou VitePress, home editorial personalizada, referência CLI gerada de Cobra, pesquisa local, temas e GitLab Pages. Preservar esses princípios na implementação, não copiar CSS, fontes, imagens, texto, código ou ativos sem direito de reutilização comprovado. Uma branch documenta uma fundação TUI; não pressupor uma implementação funcional. O protótipo HTML deste pacote é original e independente, sem dependências de rede. Ele não demonstra integração com Brain, não é o DEX reestilizado e não é produto pronto.

## Critérios de aceite da UI
- Dark padrão, light opcional funcional, persistência de preferência quando política permitir.
- Identidade consistente, rótulos PT-BR e comandos em inglês, estados explícitos de planejamento/indisponibilidade.
- Navegação por teclado, foco, busca, filtros, acessibilidade de formulários, zoom/resize/mobile 320px+, sem overflow de página; código copiável e sem segredos.
- Validação real de build e preview com base path de implantação, links, busca, assets, contraste, teclado e testes de acesso; compare baseline e candidato, sem declarar conformidade WCAG global a partir de amostras.
- Impeccable: confirmar licença/versão/suporte, instalar/invocar se autorizado, auditar/criticar, corrigir, revalidar; se indisponível, auditoria manual identificada. Não usar capturas corporativas em serviços externos sem permissão.
