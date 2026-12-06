# Isolamento e determinismo

## Dependências

- Substitua fronteiras externas ou não determinísticas quando necessário.
- Preserve a lógica real cuja correção precisa ser verificada.
- Utilize fakes simples e controláveis, com capacidades e falhas explícitas.
- Prefira interfaces existentes e mecanismos nativos antes de bibliotecas adicionais de mocking.
- Não reproduza toda a implementação dentro dos testes.

## Recursos

| Necessidade | Recurso Go |
| --- | --- |
| API HTTP controlada | httptest |
| Arquivos temporários | t.TempDir |
| Variáveis de ambiente | t.Setenv |
| Diretório de trabalho | t.Chdir, quando disponível |
| Limpeza associada ao teste | t.Cleanup |
| Comunicação em memória | net.Pipe |
| Streams | io.Reader e io.Writer |

Consulte a versão de Go adotada pelo projeto.

## Fixtures

Utilize dados sintéticos, pequenos e representativos, preservando entradas positivas e negativas relacionadas ao contrato. Não inclua credenciais, dados privados ou endereços produtivos. Utilize testdata quando arquivos externos simplificarem os cenários.

## Concorrência e tempo

- Não utilize atrasos artificiais como mecanismo de sincronização.
- Prefira canais, sinais explícitos, contextos e prazos controlados.
- Garanta o encerramento das goroutines iniciadas pelos testes.
- Utilize `t.Parallel` somente em cenários efetivamente independentes.
- Não utilize `t.Setenv` ou `t.Chdir` em testes paralelos ou com ancestrais paralelos.
- Controle relógios e fontes aleatórias quando influenciarem o resultado.

## Integrações

Teste falhas de autenticação, comunicação, respostas inválidas, limites, cancelamento e fechamento quando pertinentes. Utilize sistemas externos reais somente em escopos de teste autorizados.

## Referências oficiais

- [testing](https://pkg.go.dev/testing)
- [net/http/httptest](https://pkg.go.dev/net/http/httptest)
