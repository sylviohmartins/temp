# Ambientes

Os **contextos** associam projetos a ambientes de uma organização. Você pode consultar os contextos cadastrados e selecionar qual utilizar nas próximas operações. Um contexto não precisa ter servidor.

## Consulte os contextos

```bash
dex env list
dex env show
```

`env list` mostra os contextos disponíveis e identifica o selecionado. `env show` apresenta o contexto ativo; você também pode informar um nome específico.

```bash
dex env show exemplo/app/development
```

O nome é formado por `organização/projeto/ambiente`. Substitua-o por um contexto do seu inventário.

## Selecione um contexto

```bash
dex env use exemplo/app/development
dex env show
```

Em um terminal interativo, `dex env use` sem argumentos também permite escolher um contexto. Para scripts, informe o nome explicitamente.

::: info Selecionar não concede acesso
O contexto ativo apenas identifica o projeto e o ambiente. As operações remotas ainda dependem de recursos, vínculos de autorização, credenciais e permissões efetivas. Para logs, é necessário um `log_binding` com a ação correspondente.
:::

::: details Contextos e automação
O argumento de `env show` prevalece sobre `--context`, que prevalece sobre o contexto ativo. Consultas não alteram a seleção; `env use` persiste o contexto selecionado no estado privado do usuário.

Para trabalhar com saída estruturada:

```bash
dex --json env list
dex --json env show exemplo/app/development
```
:::

Se ainda não houver contextos cadastrados, comece pelo [Inventário](/guide/organizations). Para conhecer todas as opções, consulte a [Referência de `dex env`](/reference/dex_env).
