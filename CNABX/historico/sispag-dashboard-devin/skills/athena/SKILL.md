---
name: athena-analytics-engineering
description: Construir consultas e datasets sem fan-out, com qualidade, custo e precisão verificáveis.
---
# Engenharia analítica Athena

- Confirme engine e suporte das funções. Prefira views e datasets existentes, evolua de forma incremental. SQL deve ter parâmetros/partições de tempo e colunas explícitas; não consultar SELECT * em tabelas sensíveis. Use EXPLAIN quando aplicável; EXPLAIN ANALYZE executa consulta, use só sob orçamento. Registre bytes lidos, duração, custo estimado e janela. LIMIT não garante economia de scan.
- Separe fatos por granularidade e dimensões; use bridges para relações N:N; agregue antes de joins. Para cada join compare contagem/chave/soma antes e depois; trate órfãos explicitamente. Nunca use DISTINCT como remendo de fan-out.
- Deduplicate por chave lógica verificada e ordem determinística (versão/evento/ingestão/desempate); preserve tentativas e histórico. Modele estados atuais e as-of somente com histórico suficiente. Não escolha MAX(status) nem timestamp sem regra.
- Preserve zeros à esquerda e códigos como strings. Valores monetários DECIMAL com escala e moeda confirmadas; trate conversão de centavos e sinal. Nulos e desconhecidos distintos de zero. Use fuso America/Sao_Paulo para apresentação quando confirmado; armazenamento/semântica de cada timestamp documentados.
- Não some distinct counts de grupos sobrepostos ou percentis pré-agregados. Calcule taxas com numerador/denominador e percentis no universo correto. Compare períodos de igual cobertura, incluindo horários e dias úteis.
- Modele obrigações esperadas de retorno de inclusão, retorno de efetivação e disponibilização interna do RIC separadas dos artefatos e tentativas. Classifique tipo e finalidade; mantenha eventos de transmissão externa, confirmação de recepção (quando observável), disponibilização interna e consulta em granularidades distintas. Use anti-join para faltantes somente se universo esperado comprovado. Para atraso, as-of > prazo e não cumprido no prazo; diferencie entregue tardiamente de ainda pendente.
- Se forem necessárias tabelas auxiliares, avalie Parquet, partições, compressão e compactação; Iceberg apenas quando justificado e permitido. Sem alterações em fonte/produção. SPICE incremental precisa lidar com atualizações tardias e remoções; valide refresh/full rebuild quando necessário.
- SQL de validação independente para totais, soma monetária, status exclusivos, faltantes, repetição e cobertura. Verifique filtros de empresa/produto: filtro de produto em remessas deve ser semijoin ou universo explicitamente definido; totais por produto não são necessariamente aditivos.

Saída: SQL versionável interno, documentação de dependências, execução QAS evidenciada, resultados agregados de reconciliação, desempenho e limitações.
