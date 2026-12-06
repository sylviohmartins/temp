# Segurança

O Dex acessa informações de projetos e ambientes que podem ser sensíveis. Antes de executar uma operação, verifique **suas permissões, a origem dos dados e o destino do resultado**.

## Inventário e credenciais

- Mantenha inventários em locais controlados, como `config/orgs/` ou `~/.config/dex/orgs/`. Não publique endereços internos, caminhos privados nem informações de clientes.
- Use `auth.ref` para referenciar senhas no cofre do sistema. Não coloque segredos em YAML, código ou argumentos da CLI.
- No Linux, o Dex utiliza o Secret Service da sessão. Para SSH com chaves, utilize o método de autenticação autorizado.
- Confira a identidade do servidor em `~/.ssh/known_hosts` e valide a impressão digital por uma fonte confiável. Não aceite chaves desconhecidas automaticamente.

Saiba como preparar o [Inventário](/guide/organizations) e configurar [Credenciais](/guide/credentials).

## Acesso a servidores

No inventário, **vínculos de autorização (`bindings`) definem quais ações podem utilizar cada recurso**. Uma conexão não concede automaticamente leitura, deploy ou escrita. Os bindings também **não substituem as permissões efetivas do servidor**.

| Operação | Condição de acesso |
| --- | --- |
| Consultar logs | `log_bindings` contendo a ação (`list` ou `get`), a origem e suas raízes de leitura autorizadas. |
| Publicar em SFTP | `transfer_bindings` para cada origem, destino e conexão explícitos, `read_roots`, `publish_roots`, modo `direct` e políticas cumulativas. |
| Usar FTP sem TLS | Somente fora de produção, com autorização explícita e `--allow-insecure`. |

::: warning Conexões não criptografadas
Prefira SFTP ou FTPS com certificado validado. FTP sem TLS expõe riscos adicionais e não é permitido em produção.
:::

## Coletas e arquivos locais

`dex logs list` consulta arquivos e metadados remotos. `dex logs get` transfere arquivos completos ou eventos filtrados, respeitando os limites configurados.

- **Prévia:** `--dry-run` utiliza apenas o inventário. Não comprova conectividade nem a existência ou o volume dos arquivos remotos.
- **Destino local:** sem `--output`, a coleta aprovada usa uma pasta temporária privada. Para conservar o resultado, informe um diretório persistente.
- **Destino SFTP:** a transferência ocorre por fluxo de dados, sem precisar de arquivo intermediário local; exige `transfer_bindings` explícitos, inclusive limites de lote e confirmação quando configurada. Em execução não interativa, confirmação obrigatória não pode ser ignorada.
- **Arquivos existentes:** o Dex evita sobrescritas; no cancelamento, tenta limpar apenas os temporários criados pela execução.

::: info Antes de coletar
Confira o espaço disponível, o período solicitado e o diretório de destino. Uma prévia offline não substitui essa verificação.
:::

## Auditoria e compartilhamento

A auditoria local registra metadados operacionais, não senhas, consultas completas nem conteúdo dos logs. O arquivo de auditoria utiliza permissões restritas.

Antes de compartilhar uma coleta, examine se ela contém **dados pessoais, tokens, identificadores ou informações corporativas**. Compactar arquivos em ZIP não remove informações sensíveis nem substitui controles de acesso.

Consulte os guias de [Listar arquivos](/guide/logs-list), [Coletar logs](/guide/logs-get) e [Pesquisar conteúdo](/guide/logs-search) para os detalhes de cada operação.
