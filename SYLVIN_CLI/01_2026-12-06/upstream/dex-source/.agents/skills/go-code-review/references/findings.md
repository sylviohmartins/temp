# Achados de revisão

## Fundamentação

Um achado deve identificar:

1. Localização verificável no código.
2. Condição que produz o comportamento incorreto.
3. Consequência técnica ou operacional.
4. Evidência ou raciocínio que sustenta a conclusão.
5. Correção proporcional e verificações pertinentes.

Não invente localizações, resultados ou condições de reprodução.

## Severidade

Utilize a classificação estabelecida pelo projeto. Na ausência de convenção, adote uma escala proporcional ao impacto:

| Prioridade | Critério |
| --- | --- |
| P0 — Crítica | Impacto extremo ou generalizado, exigindo ação imediata. |
| P1 — Alta | Risco grave à segurança, integridade, disponibilidade ou operação essencial. |
| P2 — Média | Defeito relevante com impacto ou condições de ocorrência limitados. |
| P3 — Baixa | Defeito de impacto reduzido, mas com consequência verificável. |

Considere impacto, alcance, probabilidade, condições de ocorrência e possibilidade de recuperação. Preferências estilísticas e sugestões opcionais não precisam de prioridade de defeito.

## Confiança

- Confirmado: demonstrado por execução ou análise conclusiva.
- Não confirmado: condição plausível que depende de evidências adicionais.
- Oportunidade: melhoria sem defeito concreto demonstrado.

Severidade e confiança são dimensões distintas.

## Escopo

- Diferencie regressões introduzidas pela alteração de problemas preexistentes.
- Relacione achados ao objetivo da revisão.
- Registre problemas externos ao escopo separadamente quando relevantes.
- Não apresente ausência de teste como falha funcional sem demonstrar comportamento ou risco correspondente.

## Comunicação

Apresente primeiro os achados relevantes, ordenados por severidade. Seja específico, objetivo e acionável. Agrupe ocorrências somente quando compartilharem a mesma causa. Proponha a menor correção segura, sem impor solução desnecessariamente específica. Diferencie correções necessárias de sugestões opcionais. Informe verificações executadas, limitações e riscos residuais.

## Exemplo ilustrativo

P1 — Publicação pode sobrescrever um destino existente.

Local: arquivo e linha verificados durante a revisão.

Condição: o destino já existe no momento da publicação.

Consequência: perda do conteúdo anterior.

Correção: utilizar publicação exclusiva e verificar a preservação do arquivo em teste de regressão.

O exemplo demonstra o formato, não um defeito identificado em projeto real.

## Referências

- [The Standard of Code Review](https://google.github.io/eng-practices/review/reviewer/standard.html)
- [How to Write Code Review Comments](https://google.github.io/eng-practices/review/reviewer/comments.html)
