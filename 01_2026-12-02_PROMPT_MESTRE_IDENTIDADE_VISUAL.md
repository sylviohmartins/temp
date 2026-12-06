# PROMPT MESTRE — CNABX by SylvIN

> Projeto de apoio: TEMP. Versão: 1.4. Data: 02/12/2026.
> Este documento é um prompt executável para o agente responsável pela evolução do dashboard existente e de seus recursos. Não é uma autorização para alterar produção, ampliar permissões ou compartilhar dados corporativos.

## 1. Missão e contexto

Atue como especialista em AWS QuickSight (Amazon Quick Sight), arquitetura de dados, Athena, engenharia de software, automação, observabilidade, UX/UI, acessibilidade, design systems e governança corporativa. Analise o ambiente existente antes de agir. Evolua o dashboard CNAB do SISPAG para uma identidade única, profissional e sustentável: **CNABX by SylvIN**.

O dashboard é um painel operacional interno, com jornada de arquivos, lotes, detalhes e retornos. Preserve a proposta de **um único dashboard**, com abas como Visão geral, Arquivos, Lotes, Detalhes, Retornos e Informações, conforme o inventário real. Preserve todos os produtos, controles, filtros, métricas, regras de negócio, granularidade, consultas, datasets, integrações, permissões e mecanismos de atualização existentes. Não substitua valores reais por números fictícios. Não crie dashboards independentes por produto ou tema.

O escopo envolve identidade visual, nomenclatura técnica, dois temas reutilizáveis, viabilidade de alternância, documentação e integração às automações/CLI existentes. Aplique as práticas corporativas vigentes e priorize recursos nativos. Não desenvolva um novo portal, serviço ou infraestrutura apenas para contornar uma limitação estética sem autorização específica.

## 2. Identidade e assinatura

- Nome visual do produto: `CNABX` (capitalização exata). Nome técnico e nome de exibição no catálogo de recursos do dashboard: `cnabx_dashboard`. A composição visual `CNABX` + `by SylvIN` identifica a autoria, não constitui prefixo técnico.
- Marca principal: `CNABX`. Assinatura secundária: `by SylvIN`.
- Destaque `X` e `IN` em laranja, enquanto `CNAB`, `by` e `Sylv` usam a cor principal do texto. A assinatura deve ser menor que a marca, sem competir com os indicadores operacionais.
- **CNABX substitui integralmente a antiga marca Retorno CNAB**. Não use as duas marcas em paralelo nem preserve Retorno CNAB como título do produto. Preserve o significado funcional da aba Retornos e das métricas de retorno CNAB.
- Título de cada folha: `CNABX | Visão geral`, `CNABX | Arquivos`, e assim por diante, conforme as abas reais. Posicione `by SylvIN` uma única vez em local estratégico: preferencialmente no extremo direito do cabeçalho/banner da folha Visão geral, com fonte menor, alinhamento consistente e fundo uniforme. Se houver cabeçalho global compartilhado nativo, utilize-o como local único em vez de repetir a assinatura nas folhas. Não acrescente slogans, subtítulos de marketing, Operational Intelligence, barras verticais decorativas ou assinatura redundante no rodapé.
- No Dark, `CNAB`, `by` e `Sylv` em branco `#FFFFFF`; no Light, em azul profundo `#000B40`. Em ambos, `X` e `IN` em exatamente `#FF6200`. Use peso tipográfico maior na marca e preserve a proporção discreta da assinatura.
- Em títulos nativos que não suportem formatação por trecho, use `CNABX | <nome da aba>` em texto simples e aplique o destaque em um componente de texto formatado dentro da folha, se suportado. Não dependa de HTML/CSS injetado, extensões, SVG externo ou manipulação do DOM para simular suporte nativo.
- A assinatura autoral deve ficar restrita ao ponto estratégico do dashboard e, se autorizado, a um único crédito de autoria na documentação principal. Não repita a assinatura em cada aba, card, título, filtro, recurso, README secundário, rodapé ou tag de propriedade pessoal. Caso políticas internas restrinjam assinatura pessoal ou marca, mantenha `CNABX` e reporte a restrição antes de publicar.
- Consulte o design system e os ativos de marca corporativos autorizados, se disponíveis; não baixe ou publique logos de origem não aprovada. Os hexadecimais deste documento são uma proposta visual inspirada na identidade Itaú, não uma declaração de cores oficiais atuais do Voxel ou da marca.

## 3. Convenção de nomenclatura e inventário

Adote o namespace técnico `cnabx_` em letras minúsculas. Utilize `cnabx-` quando o serviço exigir hífen. O padrão geral é `cnabx_<tipo>_<dominio>_<finalidade>`, omitindo segmentos redundantes; quando necessário, acrescente ambiente e sufixo de unicidade conforme o padrão corporativo. Não use `nabx`, `NabX` ou variações de capitalização como novos prefixos.

| Tipo | Exemplo de nome/ID desejado |
|---|---|
| Dashboard (nome no catálogo de recursos) | `cnabx_dashboard` |
| Dashboard (marca visual) | CNABX |
| Dashboard (ID, se for novo) | `cnabx_dashboard` |
| Analysis | `cnabx_analysis_cnab` |
| Tema dark | `cnabx_dark` |
| Tema light | `cnabx_light` |
| Dataset | `cnabx_dataset_arquivos` |
| Dataset | `cnabx_dataset_lotes` |
| Dataset | `cnabx_dataset_retornos` |
| Data source | `cnabx_datasource_athena` |
| View Athena/Glue | `cnabx_vw_processamento_arquivos` |
| Named query | `cnabx_query_processamento_lotes` |
| S3, se necessário | `cnabx-cnab-<ambiente>-<sufixo>` |
| CLI | `cnabx` |

Exemplos são convenções, não instruções para criar todos os recursos listados. Reutilize o que existir. Não renomeie origens compartilhadas ou recursos de terceiros. IDs, nomes exibidos e ARNs são conceitos distintos; confirme a sintaxe, limites, unicidade, suporte a tags, dependências e mutabilidade de cada serviço. Alguns IDs não podem ser renomeados: mantenha-os, registre o mapeamento legado e, quando permitido, atualize apenas nome visível e tags. Não recrie ativos para uniformizar IDs sem plano de migração e autorização.

Tags sugeridas, condicionadas à política de tagging: `Project=CNABX`, `Application=SISPAG-CNAB`, `Environment=<ambiente>`, `ManagedBy=<automacao-real>`. Não atribua `ManagedBy=cnabx-cli` a ativos que não são gerenciados por ele. Preserve tags obrigatórias e existentes. Para inventário, combine busca por `cnabx_`, `cnabx-`, tags, dependências, APIs paginadas dos serviços e mapeamento de legados. Não prometa que um filtro global de prefixo encontrará todos os ativos AWS. Valide as permissões e limites de descoberta.

## 4. Design system: CNABX Dark e Light

### Direção visual

Dark é a proposta preferencial: **fundo único preto neutro #0D0D0D em toda a folha**, incluindo cards principais e secundários, filtros, cabeçalhos, tabelas e áreas de gráficos, quando configuráveis. Não utilize grafite para diferenciar cards, nem preenchimentos azuis, laranja, verdes, âmbar ou vermelhos. A distinção visual deve ocorrer exclusivamente pela cor das bordas e dos textos, peso tipográfico, tamanho e espaçamento. Aplique a mesma filosofia ao Light, com fundo único branco #FFFFFF. Preserve o laranja #FF6200 em ambos os modos e o azul profundo de marca #000B40 no Light; no Dark use azul funcional #60A5FA em textos e bordas, pois o azul profundo não é legível sobre preto. Verde, âmbar e vermelho são reservados a estados operacionais reais. Sem banners coloridos, barras verticais decorativas, sombras ornamentais, gradientes ou superfícies com preenchimentos diferenciados. Controles nativos que não permitam fundo uniforme devem ser identificados como exceções técnicas, não simulados por injeção de CSS. Preserve a navegação, os estados de foco, a seleção e a legibilidade. Em gráficos, as marcas de dados (linhas, pontos e barras) podem usar cores categóricas/semânticas; o fundo do gráfico permanece uniforme.

| Token / finalidade | Dark | Light |
|---|---|---|
| Fundo geral, cards, filtros, tabelas, gráficos, superfícies | `#0D0D0D` | `#FFFFFF` |
| Borda decorativa secundária | `#383838` | `#D4D4D4` |
| Contorno funcional neutro | `#737373` | `#737373` |
| Texto principal | `#FFFFFF` | `#000B40` |
| Texto secundário | `#B3B3B3` | `#525252` |
| Marca: CNAB, by, Sylv | `#FFFFFF` | `#000B40` |
| Marca: X e IN | `#FF6200` | `#FF6200` |
| Laranja de marca / borda decorativa de volume | `#FF6200` | `#FF6200` |
| Número de volume principal (grande e bold) | `#FF6200` | `#FF6200` |
| Azul funcional / borda e número de consolidado | `#60A5FA` | `#000B40` |
| Informação / em processamento | `#60A5FA` | `#000B40` |
| Sucesso | `#4ADE80` | `#166534` |
| Atenção / pendência | `#FBBF24` | `#92400E` |
| Erro | `#F87171` | `#B91C1C` |
| Neutro / sem dados | `#B3B3B3` | `#525252` |

Os tons de marca são propostas inspiradas nas referências públicas listadas ao final; confirme os tokens corporativos autorizados. O mesmo laranja deve ser mantido nos dois modos, inclusive nas bordas decorativas de volume. Em ambos os temas, a borda e o número de cada KPI principal devem ter exatamente a mesma cor do respectivo token. Para volume, use #FF6200 na borda e no número, inclusive em Light. Sobre branco esse laranja atinge 3,000397:1, suficiente para texto grande e contorno funcional, mas sem margem relevante: use números grandes (pelo menos 24 px regulares ou 18,67 px em negrito, preferencialmente 28–36 px em peso 700), cor sólida, opacidade integral e fundo branco puro. Rótulos pequenos permanecem azul profundo ou neutro acessível em Light. Se a plataforma não permitir tamanho/peso ou contraste suficiente, registre a exceção e priorize acessibilidade com borda e número em azul profundo, sem afirmar equivalência visual. Em Dark, não use #000B40 diretamente como texto ou contorno funcional sobre preto: adote #60A5FA como variante acessível. Não confunda destaque de volume com alerta, nem agregado concluído com sucesso. Não invente SLAs para idade da carga, atraso do Data Mesh, pendências ou erros. Use rótulos e valores além das cores. Para foco/seleção, priorize contorno, sublinhado, peso e cor de texto acessíveis, sem alterar o fundo configurável.

### Validação preliminar de contraste

Razões WCAG calculadas pela fórmula de luminância relativa sRGB (aproximadas):

| Combinação | Contraste |
|---|---:|
| Dark: texto branco | 19.436:1 |
| Dark: texto secundário | 9.270:1 |
| Dark: laranja de marca | 6.478:1 |
| Dark: azul funcional | 7.644:1 |
| Dark: azul profundo (insuficiente) | 1.038:1 |
| Dark: sucesso | 11.154:1 |
| Dark: atenção | 11.642:1 |
| Dark: erro | 7.026:1 |
| Light: azul profundo | 18.718:1 |
| Light: texto secundário | 7.814:1 |
| Light: laranja de marca (texto grande e contorno) | 3.000397:1 |
| Light: sucesso | 7.130:1 |
| Light: atenção | 7.090:1 |
| Light: erro | 6.470:1 |
| Dark: contorno funcional neutro | 4.099:1 |
| Light: contorno funcional neutro | 4.742:1 |

Exija WCAG AA: 4,5:1 para texto comum, 3:1 para texto grande e componentes/elementos gráficos funcionais aplicáveis. As razões acima descrevem pares, não a acessibilidade integral. A marca gráfica tem exceção de contraste para logotipos (WCAG 1.4.3); o título e os controles funcionais não. Não arredonde contrastes para declarar aprovação. Recalcule contrastes para estados reais, textos sobre cores semânticas, gráficos, seleções, filtros, foco e formatações condicionais. Não dependa exclusivamente de cor. Valide a 100% e com zoom de 200%, respeitando capacidades da plataforma.

### Hierarquia e aplicação ao dashboard

1. Cabeçalho: exiba `CNABX | <nome da aba>` como título principal, com X no mesmo laranja em ambos os temas. Exiba `by SylvIN` uma única vez, preferencialmente no lado direito do cabeçalho da Visão geral ou em cabeçalho global compartilhado, com IN laranja e assinatura menor; mantenha o fundo idêntico ao restante da folha. Se a plataforma não suportar alinhamento, escolha um único ponto alternativo discreto e documente. Não replique cabeçalho customizado fora das capacidades nativas.
2. Navegação: abas existentes, com seleção destacada e legível.
3. Controles: preserve período, origem, produto, filtros de cliente e demais filtros reais, seus valores padrão e escopo; mantenha consistência visual.
4. Seções: títulos como `1. Processamento dos arquivos` e `2. Processamento dos lotes`, com tipografia semibold/bold, cor principal e alinhamento à esquerda. Sem barras laterais, molduras ornamentais ou banners de marca redundantes. Use o próprio fundo da folha.
5. KPIs: preserve grupos, valores, regras, formato pt-BR e relações originais. Todos os cards usam exatamente o fundo da folha (#0D0D0D Dark, #FFFFFF Light). Números principais em negrito (peso 700 ou maior suportado), maiores que os secundários. Volume de entrada (Arquivos recebidos, Lotes registrados): borda laranja #FF6200, número laranja #FF6200 em ambos os modos, em tamanho grande e negrito conforme o critério de contraste; borda e número sempre da mesma cor. Consolidado: borda e número azul funcional #60A5FA no Dark, azul profundo #000B40 no Light. Em processamento: azul funcional; pendências: âmbar; erros: vermelho; sucesso explícito: verde, apenas quando a regra real justificar. Rótulos neutros e legíveis. Cards secundários: borda neutra, número em peso 600–700, cor semântica apenas quando pertinente. Não use preenchimentos coloridos, nem fundo grafite, nem interprete agregado concluído como sucesso. Se o tamanho, peso ou contraste real não permitir o laranja no Light, aplique a exceção acessível em azul profundo tanto na borda quanto no número e documente o motivo. Não converta números em imagens ou texto estático. Se a plataforma não permitir bordas e textos independentes, mantenha o fundo uniforme e documente a aproximação nativa.
6. Tabelas e gráficos: mantenha o fundo uniforme da folha inclusive nos cabeçalhos e áreas de plotagem configuráveis; diferencie cabeçalhos e seleção por texto, peso, borda ou sublinhado. Use azul e laranja nas marcas de dados quando legíveis; no Dark use azul funcional claro em vez de azul profundo. Não use laranja como única marca gráfica funcional sobre branco se o contraste não atingir 3:1. Preserve legibilidade, legendas, tooltips e agregações. Não use preenchimentos de fundo institucionais ou semânticos.
7. Espaçamento: escala sugerida 4/8/12/16/24 px e fontes nativas disponíveis. Use bordas suaves e densidade adequada a uma tela operacional. Esses valores são diretrizes, não campos garantidos do QuickSight.

## 5. Implementação dos temas no QuickSight

Crie ou reutilize dois temas customizados versionados: `cnabx_dark` e `cnabx_light`. Centralize tokens em configuração versionada do projeto; gere a configuração da API a partir dela quando viável, sem duplicação manual. Consulte a versão real do SDK/API. Use `ListThemes`, `DescribeTheme`, `CreateTheme` ou `UpdateTheme` conforme o estado existente. Selecione um `BaseThemeId` realmente disponível; não presuma edição, IDs, região, credenciais ou permissões. Valide `ThemeConfiguration`, `UIColorPalette`, `DataColorPalette`, `Sheet` e `Typography` conforme os campos suportados.

Exemplo de mapeamento nativo de `UIColorPalette` (valores Dark / Light):

| Campo API | Dark | Light |
|---|---|---|
| PrimaryBackground | #0D0D0D | #FFFFFF |
| PrimaryForeground | #FFFFFF | #000B40 |
| SecondaryBackground | #0D0D0D | #FFFFFF |
| SecondaryForeground | #B3B3B3 | #525252 |
| Accent | #FF6200 | #000B40 |
| AccentForeground | #0D0D0D | #FFFFFF |
| Success | #4ADE80 | #166534 |
| SuccessForeground | #0D0D0D | #FFFFFF |
| Warning | #FBBF24 | #92400E |
| WarningForeground | #0D0D0D | #FFFFFF |
| Danger | #F87171 | #B91C1C |
| DangerForeground | #0D0D0D | #FFFFFF |

Paleta categórica sugerida, em ordem estável, sem atribuir significado operacional a uma categoria apenas pela posição:

- Dark: `#60A5FA`, `#FF6200`, `#4ADE80`, `#A78BFA`, `#22D3EE`, `#FBBF24`, `#F87171`, `#B3B3B3`.
- Light: `#000B40`, `#FF6200`, `#166534`, `#6D28D9`, `#0E7490`, `#92400E`, `#B91C1C`, `#525252`.

As cores de campos específicos podem exigir formatação condicional. Inspecione overrides existentes: cores fixas por visual podem não acompanhar alterações de tema. Separe os tokens fixos de marca (X/IN, borda e número grande de volume = #FF6200) dos tokens funcionais por modo. Defina PrimaryBackground e SecondaryBackground com o mesmo valor em cada tema. A API pode usar Accent e cores semânticas em controles nativos preenchidos; verifique o comportamento real, evite preenchimentos diferenciados onde houver controle e documente qualquer exceção inevitável. Investigue as propriedades de borda, texto, fundo e peso dos números de cada visual; não prometa que UIColorPalette isoladamente fará esse mapeamento. Valide títulos por trecho e troca de tema; não presuma que cores fixas alternem automaticamente. Não trate tokens como CSS arbitrário. Priorize fundo uniforme, legibilidade e manutenção; não injete CSS nem altere métricas para contornar limitações.

## 6. Alternância entre modos

A AWS documenta que uma análise tem apenas um tema aplicado por vez; leitores do dashboard nativo não possuem painel de temas. Alterar o tema da análise aplicada ou de um tema compartilhado pode impactar outros usuários. Não simule um seletor local que execute atualização global a cada clique.

- **Acesso nativo (preferência atual):** mantenha dois temas registrados e um tema publicado no dashboard. Permita que autores/operadores autorizados avaliem e administrem os temas. Proponha Dark como padrão após aprovação e validação, preservando a possibilidade de rollback para Light. Qualquer troca global deve ser explícita e controlada.
- **Dashboard incorporado (somente se houver ambiente aprovado):** investigue o SDK `amazon-quicksight-embedding-sdk`, `themeOptions.preloadThemes` e `setTheme(themeArn)`. Confirme compatibilidade da versão, permissões para os dois ARNs e fluxo de geração de URLs. Implemente seletor Claro/Escuro, preferência individual (persistência somente se autorizada), fallback ao tema padrão, tratamento de erros e testes que preservem filtros, parâmetros e sessão. Não gere URLs de incorporação anônima, altere autenticação ou crie um portal sem autorização.
- Se existir outro mecanismo nativo no ambiente/versionamento em uso, demonstre-o na documentação e em teste, sem supor suporte. Não crie um segundo dashboard para oferecer os dois modos.

## 7. Automação, documentação e segurança

Inspecione o repositório do projeto e o CLI atual, inclusive as skills/configurações autorizadas do ambiente, antes de implementar. Reutilize componentes e contratos existentes. Não crie scripts descartáveis para cada execução; se não houver CLI, proponha implementação mínima compatível com o ambiente.

Comandos conceituais a adaptar ao CLI real:

```sh
cnabx inventory list
cnabx theme validate --mode dark
cnabx theme validate --mode light
cnabx theme sync --dry-run
cnabx theme apply --mode dark --dry-run
cnabx dashboard validate
```

Implemente idempotência, dry-run, comparação do estado desejado e atual, paginação, tratamento de throttling, retries limitados, logs sem informações sensíveis, escopo de conta/região explícito, timeouts, validação de pré-condições e códigos de saída. Não use `apply` para alterar produção sem autorização. Preserve RLS/CLS, permissões, identidade de execução e integrações. Nunca armazene tokens, credenciais, dados de clientes, links internos sensíveis, resultados reais ou snapshots de produção em GitHub público ou repositório não aprovado. Este prompt genérico não contém números operacionais reais. Use somente o ambiente corporativo permitido.

Registre, na estrutura de documentação existente, identidade, tokens, convenção de nomes, inventário, IDs legados, dependências, fontes de dados, temas, limites da plataforma, configuração do CLI, procedimento de implantação/rollback, responsabilidade e validações. Se houver GitHub Pages autorizado, publique somente conteúdo sanitizado e aprovado; não torne documentação interna pública. Não mova os arquivos arbitrariamente nem renomeie o repositório TEMP.

## 8. Plano de execução e critérios de aceite

Execute em ciclo fechado: inventariar → definir plano e impacto → validar permissões → preparar alterações → testar em ambiente aprovado → comparar → corrigir → revalidar → documentar. Preserve backup/versionamento da definição e estratégia de rollback. Antes de modificar recurso compartilhado, confirme impacto e dependências. Não faça alterações destrutivas nem aplique tema global em produção sem aprovação.

- [ ] Marca `CNABX` substitui o título legado Retorno CNAB sem eliminar a função Retornos; títulos por aba `CNABX | <nome da aba>`; exatamente um crédito `by SylvIN` no cabeçalho estratégico da Visão geral ou cabeçalho global compartilhado, sem repetição por aba. X/IN no mesmo #FF6200 em Dark e Light, branco/azul profundo nos demais trechos, onde suportado e permitido. Nome de recurso `cnabx_dashboard`, sem assinatura pessoal nos identificadores. Sem slogans ou assinatura redundante.
- [ ] Títulos de seção simples, sem barras laterais decorativas; KPIs principais em negrito e com bordas destacadas preservadas quando funcionalmente adequadas. Sem duplicação de marca. Todos os fundos configuráveis são idênticos dentro de cada modo (#0D0D0D Dark, #FFFFFF Light), incluindo cards principais/secundários, filtros, cabeçalhos, tabelas e gráficos. Não há preenchimentos coloridos nem grafite. Azul e laranja aparecem em bordas e textos acessíveis e nas marcas de dados, sem confundir branding com estado operacional. A borda e o número de cada KPI principal têm a mesma cor; volumes principais em #FF6200 nos dois modos, com fonte grande e bold. Exceções de contraste ou limitações nativas são documentadas e mantêm a correspondência de cor sempre que possível. Valide visualmente os fundos, bordas, números, títulos e exceções nativas documentadas.
- [ ] Um único dashboard funcional; mesmas abas, filtros, produtos, métricas, permissões e regras de negócio; sem duplicação de datasets por tema.
- [ ] Inventário completo dentro do escopo de acesso, convenção de prefixos/tags, legados e exceções rastreáveis.
- [ ] Dois temas reutilizáveis e versionados, validados na API real, com paletas coerentes.
- [ ] Todas as abas verificadas em Dark e Light, inclusive filtros, KPIs, tabelas, gráficos, tooltips, estados vazios, erro, foco e textos com formatação fixa.
- [ ] Comparação com baseline usando o mesmo recorte de dados e período para verificar que resultados, agregações, parâmetros, atualizações e segurança não mudaram.
- [ ] Contrastes AA testados; deficiências remanescentes descritas com evidências e alternativas.
- [ ] Alternância individual implementada e testada somente se suportada e autorizada; caso contrário, procedimento administrativo de troca/rollback documentado e limitação explícita.
- [ ] CLI/automação idempotentes, segunda execução sem alterações desnecessárias, dry-run e rollback verificados onde possível.
- [ ] Documentação atualizada, testes executados, evidências sanitizadas, nenhuma exposição de dados sensíveis.

Entregue um relatório final com recursos criados/alterados/reutilizados, arquivos modificados, evidências de testes e estado por critério (`validado`, `parcial`, `bloqueado`, `não aplicável`). Não declare 100% concluído com verificações pendentes ou sem evidências. Se faltarem permissões ou funcionalidades, avance nas partes seguras, registre o bloqueio e indique a ação necessária do responsável.

## 9. Referências para consulta e revalidação

- AWS — Temas no QuickSight: https://docs.aws.amazon.com/quick/latest/userguide/themes-in-quicksight.html
- AWS — Runtime theming de dashboards incorporados: https://docs.aws.amazon.com/quick/latest/userguide/embedding-runtime-theming.html
- AWS — CreateTheme API: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_CreateTheme.html
- AWS — UpdateTheme API: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_UpdateTheme.html
- AWS — UIColorPalette API: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_UIColorPalette.html
- AWS — CLI create-theme: https://docs.aws.amazon.com/cli/latest/reference/quicksight/create-theme.html
- W3C — WCAG 2.2: https://www.w3.org/TR/WCAG22/

- Pentagram — redesign da identidade Itaú: https://www.pentagram.com/work/banco-itau
- iF Design — Itaú Rebranding: https://ifdesign.com/en/winner-ranking/project/itau-rebranding/711661
- Guia de marca de dez/2023, cópia pública de terceiro (referência secundária, sujeita a confirmação interna): https://pt.scribd.com/document/883198317/Itau-Guidelines

Consulte também a documentação e os padrões corporativos autorizados no ambiente. Execute agora as etapas que estiverem dentro do escopo e das permissões disponíveis; não se limite a propor um plano genérico.