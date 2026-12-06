# BDD e rastreabilidade

Utilize Behavior-Driven Development quando a descrição do comportamento facilitar entendimento, manutenção ou rastreabilidade. BDD não exige um framework adicional nem comentários em todos os testes.

## Cenários

- Descreva comportamentos em linguagem reconhecível pelo domínio.
- Explicite condições iniciais, ação e resultado esperado.
- Mantenha cada expectativa coerente com as asserções reais.
- Evite descrever detalhes de implementação como requisitos de negócio.
- Utilize o idioma e o formato editorial estabelecidos pelo projeto.
- Mantenha os comentários do cenário e seus passos juntos no início do teste. Separe o bloco BDD da primeira instrução por uma linha em branco; use separação visual entre preparação, execução e asserções quando houver mudança de responsabilidade, sem fragmentar instruções relacionadas.

Exemplo ilustrativo:

```text
Cenário: Recusa a substituição de um arquivo existente
Dado um destino que já contém um arquivo
Quando a publicação exclusiva for solicitada
Então a operação deve ser recusada
E o arquivo existente deve permanecer inalterado
```

O teste correspondente deve verificar tanto a recusa quanto a preservação do arquivo.

## Identificadores

Quando o projeto utilizar IDs de cenários, preserve identificadores únicos e estáveis por comportamento. Não vincule a identidade ao caminho do arquivo ou nome da função. Verifique a convenção e os IDs existentes antes de atribuir novos. Diferencie variações de um cenário de comportamentos independentes. Não gere IDs apenas para satisfazer métricas ou apresentação.

## Metadados editoriais

- Preserve nomes técnicos e identificadores utilizados pela execução.
- Utilize títulos amigáveis quando suportados pelo projeto.
- Diferencie títulos editoriais de metadados de rastreabilidade.
- Mantenha associação inequívoca entre descrição, cenário e execução.
- Utilize fallback verificável quando não houver metadados válidos.
- Não invente descrições, IDs ou resultados ausentes.

Alterações editoriais não devem modificar fixtures, asserções ou contratos dos testes.
