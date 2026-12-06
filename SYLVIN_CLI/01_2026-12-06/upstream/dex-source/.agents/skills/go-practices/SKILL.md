---
name: go-practices
description: Orienta a implementação, manutenção e refatoração de código Go idiomático, incluindo pacotes, APIs, interfaces, erros, contexto, concorrência, recursos, dependências e desempenho. Use ao projetar ou alterar código Go em CLIs, bibliotecas, serviços e outras aplicações.
---

# Go Practices

Priorize código simples, legível, coeso e verificável. Prefira a biblioteca padrão e abstrações justificadas.

## Procedimento

1. Identifique comportamento, contratos e efeitos esperados.
2. Consulte as convenções, versão de Go e ferramentas do projeto.
3. Carregue somente as referências pertinentes.
4. Implemente a menor solução correta, preservando compatibilidade e segurança.
5. Execute as verificações aplicáveis e informe limitações.

## Referências

| Assunto | Referência |
| --- | --- |
| Pacotes, nomes, APIs e reutilização | [idioms.md](references/idioms.md) |
| Erros, contexto e recursos | [errors.md](references/errors.md) |
| Concorrência e sincronização | [concurrency.md](references/concurrency.md) |
| Ferramentas, dependências e desempenho | [tooling.md](references/tooling.md) |

## Critérios de conclusão

- Responsabilidades coesas, nomes claros, dependências acíclicas e leitura fluida: declarações e funções ordenadas, blocos lógicos separados conforme as convenções do projeto.
- Contratos preservados, falhas tratadas e recursos liberados.
- Concorrência e cancelamento controlados.
- Abstrações, dependências e otimizações justificadas.
- Verificações relevantes executadas ou limitações explicitadas.
