# Concorrência

- Introduza concorrência quando houver benefício concreto. Defina ciclo de vida, propriedade, cancelamento, propagação de erros e encerramento das goroutines.
- Use canais para comunicação e coordenação, mutexes para estado compartilhado quando apropriado, e imutabilidade ou transferência de propriedade para evitar compartilhamento desnecessário.
- Não sincronize por atrasos artificiais. Defina quem fecha canais e evite acessos mutáveis sem sincronização.
- Limite workers, filas, memória, conexões e I/O conforme os recursos disponíveis.
- Interrompa novas tarefas após cancelamento, trate tarefas em andamento e preserve resultados parciais conforme o contrato.
- Teste concorrência, falhas e encerramento. O race detector identifica corridas observadas, não prova sua inexistência.
- Meça o benefício antes de aumentar paralelismo ou complexidade.

## Referências

- [Go memory model](https://go.dev/ref/mem)
- [Race detector](https://go.dev/doc/articles/race_detector)
- [sync](https://pkg.go.dev/sync)
