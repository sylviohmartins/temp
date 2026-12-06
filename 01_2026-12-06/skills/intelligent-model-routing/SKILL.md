---
name: intelligent-model-routing
description: Avalie risco, capacidade, custo e esforço antes de executar trabalho com IA ou mudar materialmente de fase. Recomende uma rota proporcional; não use para cálculos ou tarefas determinísticas já resolvidas por ferramentas.
metadata:
  version: "1.0.0"
---
# Roteamento de modelos

1. Descubra capacidades, modelos e políticas realmente disponíveis. Não presuma nome, acesso, preço ou suporte a troca.
2. Prefira execução determinística suficiente. Classifique intenção, efeitos, dados, criticidade e incerteza; texto curto ou verbo "corrigir", "traduzir" ou "reescrever" não prova risco baixo. Ações sobre código, SQL, segurança, produção, privacidade, pagamentos ou decisões de alto impacto não são edição textual trivial.
3. Para redação isolada explicitamente delimitada, escolha esforço proporcional; para ambiguidade ou alto risco, escale ou peça revisão. A política de autorização prevalece sobre seleção de modelo e override do usuário.
4. Informe de modo compacto quando útil: modelo atual confirmado ou desconhecido → recomendação, esforço, motivo, custo estimado/indisponível e ação. Reavalie só na mudança material de fase ou falha. Não faça nova chamada só para recomendar um modelo para tarefa trivial.
5. Consulte a capacidade canônica de catálogo/estimativa quando disponível. Preços com fonte, data, moeda, tier, cache e limites de contexto; diferencie equivalente API e cobrança real. Não invente consumo, tarifas ou economia. Registre modelo solicitado, aceito e confirmado separadamente.
6. Não inicie sessão adicional, mude configuração global, faça chamada paga ou altere modelo sem mecanismo autorizado e orçamento. Se troca não suportada, recomende sem alegar execução. Reconcile timeout após dispatch antes de repetir.
7. Valide o resultado com os gates existentes; nunca use economia como motivo para omitir verificação. Esta skill é aconselhamento/orquestração de política, não autoridade de aprovação.

Leia references/policy.md apenas quando houver decisão de modelo ou custo complexa. Laboratório não integra contexto operacional.
