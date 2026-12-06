# Credenciais

O Dex utiliza referências para acessar senhas armazenadas no **cofre do sistema**, sem gravá-las nos arquivos YAML. Assim, o inventário identifica a credencial necessária, mas não contém seu valor.

## 1. Configure a referência

Uma conexão que utiliza autenticação por senha pode apontar para uma referência como esta, dentro de `connections.yaml`:

```yaml
auth:
  method: password
  user: usuario-de-servico
  ref: exemplo/development/servidor-01
```

O objeto `auth` pertence à conexão, não ao projeto ou ao servidor. A referência precisa ser a mesma utilizada no comando de cadastro: ela identifica o segredo, mas não contém a senha.

## 2. Cadastre e consulte

No Linux, o Dex utiliza o **Secret Service** da sessão do usuário, como o GNOME Keyring ou o KWallet. O serviço precisa estar disponível e desbloqueado.

```bash
dex credentials set exemplo/development/servidor-01
dex credentials status exemplo/development/servidor-01
```

O `set` solicita senha e confirmação em um terminal interativo, com a entrada mascarada. O `status` informa se a referência existe, sem revelar o conteúdo.

::: info Cofre indisponível?
Se o Secret Service não estiver ativo ou desbloqueado, o Dex informa o problema. Ele não salva a senha em texto como alternativa. A CLI utiliza uma biblioteca Go e não exige a instalação do comando `secret-tool`.
:::

## 3. Remova uma credencial

Quando uma referência não for mais necessária, remova-a do cofre:

```bash
dex credentials remove exemplo/development/servidor-01
```

O comando pede confirmação. Para uma execução não interativa, existe a opção `--yes`, que confirma a remoção sem perguntas.

::: warning
A remoção apaga a senha correspondente do cofre. Os arquivos do inventário não são atualizados automaticamente; revise também as referências que ainda utilizam essa credencial.
:::

## Outros métodos de autenticação

Em conexões SSH/SFTP, o Dex também aceita `auth.method: ssh-agent` ou `ssh-key`, sem recorrer ao cofre de senhas. A identidade do servidor continua sendo verificada por `~/.ssh/known_hosts`, seja na autenticação por senha ou por chave.

::: details Detalhes técnicos
No Linux, o acesso ao cofre utiliza o protocolo Secret Service via D-Bus. O código cliente faz parte do executável Go, inclusive quando compilado com `CGO_ENABLED=0`; o serviço de armazenamento permanece uma dependência do ambiente de execução.

A autenticação por senha em SSH pode utilizar os métodos `password` e `keyboard-interactive`. Para conhecer as proteções de conexão e compartilhamento de arquivos, consulte [Segurança](/guide/security).
:::

Consulte a [referência de `dex credentials`](/reference/dex_credentials) para todas as opções dos comandos.
