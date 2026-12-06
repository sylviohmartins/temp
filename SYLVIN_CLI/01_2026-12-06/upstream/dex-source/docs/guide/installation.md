# Instalação

Para usar o Dex, você precisa do executável. Nesta etapa do projeto, a forma documentada é compilá-lo a partir do código-fonte. Não é necessário configurar servidores ou credenciais para consultar a ajuda.

## Pré-requisitos

Tenha acesso ao repositório e instale o [Git](https://git-scm.com/). Para compilar, use o [mise](https://mise.jdx.dev/) ou uma versão de Go compatível com a indicada em `.mise.toml`.

## 1. Compile o Dex

Na **raiz do repositório** `dex`, escolha uma das opções:

::: code-group

```bash [Com mise]
mise install
mise exec -- go mod download
mise run build
```

```bash [Com Go instalado]
go mod download
sh scripts/build.sh
```

:::

O script gera `bin/dex`. Confira o executável:

```bash
./bin/dex --version
./bin/dex --help
```

## 2. Instale no PATH

Você pode continuar executando `./bin/dex` na raiz do repositório. Para chamar `dex` de qualquer diretório, instale uma cópia em uma pasta do seu usuário.

No **Linux ou macOS**:

```bash
mkdir -p "$HOME/.local/bin"
install -m 755 ./bin/dex "$HOME/.local/bin/dex"
export PATH="$HOME/.local/bin:$PATH"
dex --help
```

O `export` acima vale para a sessão atual. Caso `~/.local/bin` ainda não esteja no seu `PATH`, adicione essa configuração ao arquivo de inicialização do seu shell, como `~/.bashrc` ou `~/.zshrc`. Quando recompilar o Dex, copie novamente o executável para atualizar a instalação.

::: tip
O Dex não depende de Bun para executar. Bun e VitePress são utilizados para desenvolver o site de documentação.
:::

::: details E a instalação por download?
Antes de instalar um binário publicado, confira os artefatos e as instruções da versão no repositório oficial. Esta página não pressupõe um instalador ou endereço de download disponível.
:::

## Próximo passo

Siga o [Primeiro uso](/guide/getting-started) para conhecer os comandos e configurar seu primeiro contexto.
