---
name: corporate-dashboard-design-system
description: Extrair o Design System aprovado do PPT e produzir UX gerencial clara e verificável.
---
# Design e experiência

1. Localize no contexto autorizado o PPT indicado pelo usuário, versão, owner, layouts e exemplos. Leia slides, masters, layouts, tema, fontes, cores, shapes, tabelas, espaçamentos, ícones, padrões de gráficos e notas relevantes. Renderize slides representativos e compare visualmente; não apenas extrair texto. Se PPT ausente/inacessível, documente bloqueio e não invente tokens oficiais.
2. Produza matriz interna de tokens: nome, valor, uso, slide/master de origem, status, equivalente QuickSight. Inclua fundo, texto, marca, dados categóricos, estados semânticos, contraste, tipografia, títulos, legendas, grade, espaçamentos, bordas, tamanhos, comportamento responsivo. Não exporte o PPT, fontes ou assets internos para repo público.
3. Fidelidade: use tema nativo ou recurso suportado, sem hacks frágeis. Identifique limites de fontes/layout e registre desvios e alternativas aprovadas. Marca não é status; não use cor sozinha (rótulo/ícone/forma quando viável); contraste legível, unidades e eixos claros.
4. Visão geral: título explícito, QAS, última atualização e data de corte, período, filtros relevantes, 6–10 KPIs prioritários, evolução, situação e tabela por produto/comunicação; exceções acionáveis. Não exiba 40 cartões. Evite 3D, velocímetros redundantes, siglas sem glossário, cores decorativas e texto truncado. Número, unidade, base temporal e comparação legíveis. Não use dados fictícios como reais.
5. Proponha abas conforme evidência: Visão geral; Arquivos e processamento; Pagamentos; Retornos à empresa; RIC e atendimento (ou abas combinadas com blocos claramente separados); Rejeições e ocorrências; Clientes e atendimento; Desempenho e disponibilidade; Conciliação e integridade. Consolide ou desdobre se a jornada justificar. Um mesmo conceito tem o mesmo nome, fórmula e cor.
6. Público: gerente entende situação e tendência sem termos técnicos; negócio enxerga produto e conversão; central encontra protocolo, disponibilidade/atualização do RIC e ação; operações identifica fila; tecnologia chega à causa e telemetria. Use detalhe sob demanda e filtros explícitos, evitando expor PII.
7. Teste desktop na resolução alvo, estados vazios, filtros, drill, ordenação, formatação BR, números longos, paleta e acessibilidade. Compare screenshots com PPT dentro do ambiente autorizado. Faça revisão adversarial: peça a cada perspectiva para interpretar as métricas sem explicação oral. Corrija as ambiguidades.

Saída: tokens com origem, wireframe, configuração de tema, mapa de visuais, matriz de conformidade visual e evidência de renderização interna.
