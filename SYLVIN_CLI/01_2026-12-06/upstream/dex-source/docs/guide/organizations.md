# Inventário

O inventário reúne projetos, ambientes e os recursos que o Dex pode utilizar. Você configura essas informações uma vez e as reutiliza nos comandos. **Não é necessário cadastrar um servidor para criar um projeto ou ambiente.**

## 1. Crie uma organização

```bash
dex config init exemplo --label "Organização de exemplo"
dex config path
```

O Dex cria os arquivos em `~/.config/dex/orgs/exemplo/`, a menos que você tenha definido `DEX_ORGS_DIR`. Uma organização existente não é sobrescrita.

```text
exemplo/
├── index.yaml
├── projects.yaml
├── environments.yaml
└── contexts.yaml
```

Esses quatro arquivos são suficientes para começar. Os arquivos adicionais dependem das operações que você pretende realizar.

## 2. Cadastre um projeto e um ambiente

O `index.yaml` identifica a organização e lista os documentos utilizados:

```yaml
version: 5
organization:
  id: exemplo
  label: Organização de exemplo
includes:
  - projects.yaml
  - environments.yaml
  - contexts.yaml
```

Em `projects.yaml`, adicione um projeto:

```yaml
projects:
  - id: app
    label: Minha aplicação
```

Em `environments.yaml`, declare o ambiente:

```yaml
environments:
  - id: development
    label: Desenvolvimento
    tier: nonproduction
```

Por fim, associe os dois em `contexts.yaml`:

```yaml
contexts:
  - project_ref: app
    environment_ref: development
```

O contexto resultante será `exemplo/app/development`. O mesmo recurso pode atender diferentes projetos sem precisar ser cadastrado várias vezes.

## 3. Valide e selecione o contexto

```bash
dex config validate
dex env list
dex env use exemplo/app/development
dex env show
```

`config validate` verifica os arquivos e suas referências **sem acessar servidores ou credenciais**. Se houver inconsistências, corrija os campos indicados e valide novamente.

O contexto selecionado facilita as próximas operações, mas não concede permissões nem cria recursos automaticamente. Veja também [Ambientes](/guide/environments).

## 4. Adicione recursos conforme a tarefa

Para consultar logs remotos, por exemplo, o Dex precisa conhecer a origem, a conexão e a autorização de leitura. Essas informações ficam separadas do projeto e do ambiente.

::: details Exemplo: fonte de logs em SFTP
Crie `resources.yaml` para identificar o host:

```yaml
resources:
  - id: app-dev
    kind: host
    spec:
      hostname: app-dev.example.org
```

Em `connections.yaml`, indique o transporte e a autenticação:

```yaml
connections:
  - id: app-dev-sftp
    transport: sftp
    target_ref: host/app-dev
    endpoint:
      host: app-dev.example.org
      port: 22
    auth:
      method: ssh-agent
      user: operador
```

Em `bindings/logs.yaml`, associe a origem ao contexto e às ações permitidas:

```yaml
log_bindings:
  - id: app-development
    context_ref: exemplo/app/development
    actions: [list, get]
    sources:
      - kind: filesystem
        resource_ref: host/app-dev
        connection_ref: app-dev-sftp
        roots: [/srv/logs/app]
    profile:
      format: was
      app_prefixes: [app]
      jvm_regex: '^Srv[[:alnum:]]+$'
```

Inclua os três caminhos novos em `index.yaml`:

```yaml
includes:
  - projects.yaml
  - environments.yaml
  - contexts.yaml
  - resources.yaml
  - connections.yaml
  - bindings/logs.yaml
```

O exemplo utiliza nomes e endereços fictícios. Substitua-os pelas referências e raízes efetivamente autorizadas. O perfil `was` é específico de logs compatíveis com WebSphere.
:::

::: warning A configuração não concede acesso
A validação confirma o inventário, não a conectividade. A consulta de logs depende de `log_bindings` com a ação autorizada e de permissões reais no servidor. A publicação em outro destino SFTP também exige um `transfer_binding` que autorize cada origem, destino e caminho. Não use uma conexão cadastrada como autorização implícita.
:::

## Organização dos arquivos

O catálogo distingue informações que podem ser reutilizadas:

| Documento | O que representa |
| --- | --- |
| `projects.yaml` e `environments.yaml` | Projetos e ambientes. |
| `contexts.yaml` | Associação entre projeto e ambiente. |
| `resources.yaml` | Hosts, repositórios, serviços e outros recursos. |
| `connections.yaml` | Endpoints, transportes e referências de autenticação. |
| `bindings/*.yaml` | O uso autorizado de recursos em cada operação. |

::: details Outros documentos e regras técnicas
Dependendo dos recursos declarados, o inventário também pode conter `integrations.yaml`, `presets.yaml` e `policies.yaml`. Os vínculos especializados podem descrever repositórios, deploys, verificações de saúde, monitoramento, releases ou transferências. **A existência desses contratos não significa que todos os comandos e providers já estejam disponíveis.**

O `index.yaml` inclui explicitamente cada arquivo adicional. A descoberta do catálogo segue `DEX_CONFIG` (manifesto `index.yaml`) → `DEX_ORGS_DIR` → diretório XDG `dex/orgs`. O formato atual exige `version: 5`; formatos antigos não são carregados.

A validação utiliza JSON Schema Draft 2020-12 e regras Go para relações, políticas e isolamento entre organizações. Não faz chamadas remotas.
:::

Para utilizar o inventário, consulte os guias de [Trabalhar com logs](/guide/logs-contract), [Ambientes](/guide/environments) e [Credenciais](/guide/credentials).
