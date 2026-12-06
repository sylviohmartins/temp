# Interface de terminal (TUI)

## Responsabilidades

Use uma TUI como adaptador de capacidades operacionais, não como segunda implementação da CLI. A inicialização deve ser explícita, sem alterar a entrada convencional do produto. Prefira o ciclo de mensagens do Bubble Tea, os estilos Lip Gloss e os componentes Bubbles ou Huh quando adequados; não introduza wrappers sem benefício demonstrável.

## Composição

O App Shell mantém as regiões compartilhadas; as páginas fornecem conteúdo e ações contextuais.

| Região | Responsabilidade |
| --- | --- |
| Header | Identidade, versão e ações globais. |
| Barra de contexto | Organização, projeto, ambiente e contexto, quando aplicáveis. |
| Sidebar | Navegação entre capacidades disponíveis. |
| Main | Conteúdo e estado da página ativa. |
| Status bar | Resultado, andamento ou falha de operações reais. |
| Footer | Atalhos e orientações contextuais. |

Organize a apresentação em modelos de aplicação, página e componente conforme suas responsabilidades. Introduza pacotes de shell, tema, componentes e páginas apenas quando houver consumidores. Não crie um framework interno de navegação antecipadamente.

## Estado e execução

- Separe estado de negócio, estado global da sessão e estado local da página. Não mantenha credenciais em modelos de apresentação.
- Distribua eventos globais e locais conforme foco, rota e contexto. Não capture teclas de texto como atalhos globais durante a edição.
- Renderize a partir do estado, sem I/O ou efeitos. Acione capacidades por comandos de efeito e converta resultados e progresso em mensagens tipadas.
- Propague contexto e cancelamento. Controle filas, tamanho de mensagens e goroutines; evite bloquear o loop de eventos.
- Identifique cada operação e descarte mensagens obsoletas. Invalide resultados dependentes de contexto quando ele mudar, preservando isolamento entre organizações.
- Utilize o mesmo ciclo operacional das demais interfaces. Não execute comandos Cobra, interprete sua saída ou acesse providers diretamente; não contorne autorização, prévia ou confirmação.
- Registre auditoria uma única vez por operação, sem incluir consultas, conteúdo de logs ou segredos.

## Identidade e adaptação

- Reutilize cores e símbolos semânticos existentes. Respeite NO_COLOR, contraste e foco visível; não comunique estado apenas por cor.
- Calcule regiões em colunas e linhas, considerando largura visual de Unicode e espaço disponível. Adapte sidebar, contexto e painéis; não imponha dimensões em pixels.
- Mantenha uma região principal substituível e atalhos contextuais. Garanta navegação por teclado, acesso ao menu e recuperação após redimensionamento.
- Apresente carregamento, vazio, atenção, sucesso, erro e cancelamento conforme resultados reais; não exiba capacidades indisponíveis como operacionais.
- Detecte capacidades de entrada e saída, respeite automação e modos estruturados e restaure o terminal ao encerrar ou falhar.
- Sanitizar dados externos antes da renderização é obrigatório: não interprete sequências de controle, escapes ANSI ou OSC vindos de logs ou outras fontes não confiáveis. Preserve dados operacionais autorizados e limites de memória.

## Validação

Verifique paridade das capacidades, transições de estado, foco, atalhos, renderização, redimensionamento, resultados parciais, cancelamento e mensagens obsoletas. Use testes determinísticos, fixtures sintéticas e sessões PTY para o ciclo de vida real. Preserve as convenções do projeto e execute as verificações de qualidade aplicáveis.

Consulte também [arquitetura](architecture.md), [experiência no terminal](terminal.md) e [configuração](configuration.md).
