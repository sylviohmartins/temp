# Segurança e fronteiras de confiança

## Método

Identifique entradas não confiáveis, fronteiras de confiança, capacidades concedidas e efeitos possíveis. Rastreie os dados até o ponto de utilização e verifique os controles efetivamente aplicados. Considere o modelo de ameaça e as permissões necessárias para explorar a condição.

## Superfícies de risco

### Credenciais e dados sensíveis

- Vazamento por logs, erros, saídas, auditoria, relatórios ou temporários.
- Armazenamento inadequado de segredos.
- Exposição de informações além do necessário.

### Autorização

- Operações sem permissões ou capacidades verificadas.
- Confusão entre seleção de contexto, autenticação, autorização e confirmação.
- Overrides que enfraquecem políticas obrigatórias.
- Acesso entre organizações, projetos ou ambientes sem autorização.

### Arquivos e armazenamento

- Travessia de caminhos e acesso fora das raízes permitidas.
- Links simbólicos e corridas entre validação e acesso.
- Sobrescrita indevida, permissões excessivas e temporários inseguros.
- Remoção de dados que não pertencem à operação.

Normalização de caminhos não substitui confinamento efetivo.

### Comunicação externa

- Validação insuficiente da identidade remota e de certificados.
- Destinos, redirecionamentos e conexões não autorizados.
- Ausência de limites, timeouts ou controle de recursos.
- Retries que repetem efeitos sem garantias de segurança.

### Execução e configuração

- Injeção de comandos ou argumentos não validados; prefira argumentos separados, sem interpolação de entradas não confiáveis em shell.
- Interpretação insegura de conteúdo declarativo.
- Referências inválidas, parsing sem limites e configuração ambígua.
- Efeitos destrutivos ou persistentes sem os controles necessários.

### Dependências

- Vulnerabilidades aplicáveis à versão e ao contexto utilizados.
- Dependências não confiáveis ou introduzidas sem necessidade.
- Atualizações incompatíveis ou que enfraquecem controles existentes.

Não classifique uma dependência como vulnerável apenas pela idade.

## Verificação

Utilize análise estática, testes e ambientes controlados conforme a necessidade. Não execute operações destrutivas ou exploração em sistemas reais para demonstrar um achado. Preserve a confidencialidade das evidências e diferencie condições comprovadas de riscos ainda não confirmados.

## Referências

- [OWASP Secure Code Review](https://cheatsheetseries.owasp.org/cheatsheets/Secure_Code_Review_Cheat_Sheet.html)
- [Traversal-resistant file APIs](https://go.dev/blog/osroot)
- [Go Vulnerability Management](https://go.dev/security/vuln/)
