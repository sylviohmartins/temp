> Evidência histórica da investigação anterior; seleção definitiva em ../upstream/SELECTION.json. Não executar novas buscas de branches.

# DEX — evidências de referência (06/12/2026)

Análise autorizada no PREDATORH300 via DCR. Clone privado mantido no dispositivo. Este documento contém apenas resumo técnico; nenhum código/ativo privado do DEX foi copiado para o pacote.

## Branches observadas

| Branch | Commit abreviado | Commits exclusivos de main / branch | Leitura |
|---|---|---:|---|
| main | 443f71f | 0 / 0 | baseline compilada e testada |
| chore/88-preparacao-v0.1.1 | da5bb01 | 11 / 1 | preparação da release |
| chore/91-lint-global | ff3b203 | 7 / 0 | lint |
| milestone/11-host-local | c852b85 | 12 / 0 | host local |
| milestone/24-legibilidade-go | 443f71f | 0 / 0 | mesma revisão de main |
| milestone/25-tui-foundation | ad97cb5 | 0 / 1 | fundação documental/arquitetural TUI; compilada e testada |
| refactor/89-format-go | 244877c | 9 / 0 | formatação |
| refactor/90-ordem-go | 3d75b44 | 8 / 0 | organização Go |
| release/v0.1.1 | 0e73061 | 10 / 0 | release |

Tags v0.1.0 e v0.1.1. Inspeção de refs, árvores, diferenças e arquivos selecionados; não é uma auditoria linha a linha de todos os commits. Nenhum arquivo LICENSE/COPYING/NOTICE identificado nas árvores das nove branches. Confirmar direitos e termos com titular antes de adaptar ou redistribuir.

## Instalação isolada

- Windows: `%LOCALAPPDATA%/SylvIN/toolchains/go1.27.4` e `bun1.4.5`, sem alterações de PATH global. Go e Bun de fontes oficiais e hashes SHA-256 conferidos. Go Windows: `178ab98950ac69ab25069307dc6ade79f3816e414cce95b4da166a115cde1e7e`; Bun: `815ab45ec7f549abf87e6869584b506eab088e24225683957b7e150b47d6de30`.
- WSL Ubuntu: `~/.local/share/sylvin-review/toolchains/go1.27.4/go`, arquivo Linux SHA-256 `7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840`; clone local e cache no mesmo workspace privado. Sem sudo ou mudança global de ferramentas.
- Build documental VitePress 1.6.4 via Bun 1.4.5 no clone Windows: instalação frozen lockfile/ignore scripts, audit sem vulnerabilidades reportadas (179 pacotes examinados), `bun run docs:build` exit 0, 45 HTML. Não prova ausência de vulnerabilidades em todas as dependências.
- Windows Go build falhou por dependências Linux; não alterado. WSL Go build, go mod verify, --version, --help e go vet bem-sucedidos. Primeiro teste WSL revelou umask incompatível e `/tmp` tmpfs menor que reserva 5 GiB. Corrigido ambiente de teste: diretório privado no filesystem Linux, TMPDIR explícito e umask 022, sem alterar código, testes ou proteção. Suíte curta e suíte completa main: 58 pacotes ok, 3 sem testes; branch TUI: 58 pacotes ok, 3 sem testes. Sem falhas finais, source status limpo. Não confundir pacote aprovado com número de casos individuais. Não executados: toda pipeline CI, race/mutation/integrações condicionais e acesso a sistemas reais, release e deploy.

## Reproduzir no dispositivo onde instalado

No WSL (comando local; não substitui instalação aprovada em outro ambiente):

```bash
ROOT="$HOME/.local/share/sylvin-review"
export PATH="$ROOT/toolchains/go1.27.4/go/bin:$PATH"
export GOTOOLCHAIN=local GOWORK=off
export GOMODCACHE="$ROOT/mod-cache" GOCACHE="$ROOT/build-cache"
export TMPDIR="$ROOT/tmp"
cd "$ROOT/dex-main-443f71f"
./bin/dex --version
./bin/dex --help
(umask 022; go test -mod=readonly -count=1 ./...)
go vet -mod=readonly ./...
```

O build de docs está em `docs/.vitepress/dist` no clone Windows sob `%TEMP%/sylvin-dex-review-20261206030153`. Logs WSL em `~/.local/share/sylvin-review/test-main-full.log` e `test-tui.log`. Usar o mecanismo de preview local autorizado e não publicar. O pacote não contém o clone nem o HTML do DEX. O protótipo SylvIN é independente, e os resultados de teste são de laboratório.
