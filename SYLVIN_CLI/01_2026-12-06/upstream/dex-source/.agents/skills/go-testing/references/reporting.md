# Relatórios e evidências

## Fontes de dados

| Evidência | Fonte |
| --- | --- |
| Execução | Resultados e eventos reais dos testes. |
| Cobertura | Perfis de instrumentação e métricas verificadas. |
| Mutação | Resultados produzidos pela ferramenta de mutação. |

Não derive uma métrica de outra nem invente resultados ausentes.

## Execução

- Utilize formatos nativos disponíveis, como `go test -json`.
- Preserve pacote, teste, subteste, estado e duração quando conhecidos.
- Diferencie aprovação, falha, skip e resultado indeterminado.
- Apresente falhas de compilação e pacote, mesmo sem cenário correspondente.
- Defina a semântica das contagens, evitando duplicar testes-pai e subtestes; preserve falhas próprias dos pais.
- Não some indiscriminadamente durações paralelas para representar tempo total.
- Mantenha metadados editoriais separados da identidade técnica da execução.

## Cobertura e consolidação

- Consolide somente resultados compatíveis e provenientes das mesmas fontes.
- Utilize blocos e denominadores oficiais, evitando médias de percentuais incompatíveis.
- Preserve a distinção entre suítes individuais e resultados consolidados.
- Trate perfis inválidos, fontes ausentes e ausência de instruções instrumentadas explicitamente.
- Não publique resultados obsoletos como evidência de uma nova execução.
- Compare indicadores com a ferramenta de cobertura de referência.

## Mutação

Identifique versão da ferramenta, escopo e estado da execução. Preserve classificações e métricas originais. Diferencie execução parcial, ausência de mutações elegíveis e análise concluída. Não apresente ausência de resultados como eficácia de 100%. Permita identificar mutações relevantes e suas localizações quando disponíveis.

## Apresentação

Quando houver relatórios próprios:

- Apresente escopo, estado, contagens e métricas verificáveis.
- Facilite localização de falhas, cenários e lacunas.
- Preserve identificadores e valores técnicos.
- Utilize filtros, agrupamentos e visualizações proporcionais ao volume de dados.
- Mantenha acessibilidade e consistência visual conforme o projeto.
- Escape conteúdo não confiável e sanitize informações sensíveis.
- Restrinja acesso a artefatos com código-fonte ou diagnósticos privados.
- Disponibilize links somente para artefatos existentes.

## Integridade

Preserve o status de falha da execução, mesmo quando o relatório for gerado. Diferencie falha dos testes de falha na geração de artefatos. Reporte dados ausentes, inválidos ou incompletos. Valide contagens, estados, métricas e formatos com fixtures representativas. Utilize scripts, ferramentas e políticas de publicação estabelecidos pelo projeto.
