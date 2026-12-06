---
name: dashboard-data-discovery
description: Investigar fontes autorizadas Athena e documentar semântica, chaves, qualidade e cobertura sem pressupor schemas.
---
# Descoberta orientada a evidência

1. Inspecione baseline e queries existentes. Identifique catálogo, bancos, views, tabelas, partições, engine, workgroup e data sources. Delimite escopo autorizado, orçamento e janela. Use information_schema.tables/columns, SHOW CREATE TABLE, DESCRIBE e Glue quando disponível. Não execute varredura indiscriminada do catálogo.
2. Faça mapa de fontes candidatas: remessa, lote, detalhe, segmento, movimento, produto, pagamento, eventos, RIC/consulta interna, retorno de inclusão, retorno de efetivação, transmissão externa, disponibilização interna, telemetria de consulta, ocorrência, contrato/empresa, calendário e atendimento. Pesquise equivalentes reais, não crie nomes físicos por inferência.
3. Para cada fonte, registre finalidade, origem, proprietário, camada, tipo, granularidade, chave candidata, partições, retenção, atualização, campos temporais e estados. Investigue campos json/estruturados e versões sem expor valores sensíveis.
4. Prove chave e cardinalidade com contagens, duplicidade, distribuição de nulos, distinct, min/max temporal e anti-joins em janela limitada. Teste relações 1:1, 1:N, N:N e órfãos. Não trate igualdade de nomes ou amostra como prova de relacionamento.
5. Verifique se rejeições estruturais impedem identificação de lote/instrução; não inferir zero pagamentos a partir de remessa ilegível. Separe tentativas físicas e entidades lógicas. Identifique retries, deduplicação, eventos fora de ordem, timestamps de evento vs ingestão.
6. Investigue fonte de verdade por estado e valor; compare evento e snapshot; descubra lacunas temporais, ambiente sintético, contratos e SLAs. Verifique se dados do QAS suportam todos os estados e não generalize para produção.
7. Registre evidências no workspace corporativo aprovado: referência de consulta, janela, contagens agregadas, conclusão, confiança, dependências. Nunca registre payload bruto, dados pessoais ou nomes internos no repo público.
8. Gere matriz de viabilidade de métricas. Para cada dúvida, escolha a menor consulta capaz de refutar hipótese. Continue até esgotar hipóteses úteis ou atingir limite; sinalize lacunas com impacto e próxima ação.

Saída: inventário de fontes, ER/lineage confirmado, dicionário semântico, perfil de qualidade, matriz de relações e oportunidades. Evidência de fonte e teste é obrigatória.
