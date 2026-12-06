# Estratégia de testes

## Níveis de teste

| Nível | Finalidade |
| --- | --- |
| Unitário | Verificar comportamentos de uma responsabilidade com dependências controladas. |
| Integração | Verificar a interação entre componentes reais. |
| Contrato | Verificar garantias de interfaces, adapters e integrações. |
| End-to-end | Verificar fluxos representativos pela interface pública. |
| Arquitetura | Verificar restrições estruturais e fronteiras de dependência. |

Escolha o menor nível que ofereça evidência suficiente. A classificação depende dos componentes efetivamente exercitados, não do nome ou diretório do teste.

## Seleção de comportamentos

Considere, conforme o contrato:

- Sucesso e ausência de resultados.
- Entradas inválidas e valores de fronteira.
- Falhas de dependências e resultados parciais.
- Cancelamento, timeout e liberação de recursos.
- Repetição, idempotência e efeitos persistentes.
- Autorização, integridade e proteção de dados.

Não crie cenários apenas para preencher categorias.

## Contratos públicos

Teste efeitos observáveis e resultados, incluindo situações em que nenhum efeito deve ocorrer. Utilize integração para interações relevantes e end-to-end para fluxos significativos, evitando repetir todas as combinações unitárias. Execute integrações externas somente em ambientes isolados e autorizados.

## CLIs

Considere argumentos, opções, ajuda, códigos de saída, saídas humanas e estruturadas, modos interativos e não interativos, prévia, confirmação, efeitos autorizados, cancelamento e redirecionamento. Verifique os contratos realmente oferecidos pela aplicação.

## TUI

Teste as regras nas capacidades compartilhadas e os adapters pela equivalência de entradas e resultados. Nas páginas, valide transições de estado, roteamento de eventos, foco, atalhos, dimensões em células, estados de erro e cancelamento, descarte de eventos obsoletos e sanitização de dados. Use mensagens determinísticas e dependências controladas; complemente com sessões PTY para inicialização, restauração do terminal e fluxos reais. Verifique fronteiras arquiteturais com casos permitidos e proibidos, sem criar pacotes de produção artificiais.
