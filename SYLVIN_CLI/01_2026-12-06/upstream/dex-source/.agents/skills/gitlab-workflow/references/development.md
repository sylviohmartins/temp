# 04 — Desenvolvimento

Implemente uma entrega autorizada em uma branch de trabalho, preservando o contexto e a integridade do repositório.

## Branches e destinos

Quando o projeto adotar integração por milestone, use esta matriz; nos demais projetos, respeite a política local. `main` representa a branch estável configurada.

| Origem | Destino | Finalidade |
| --- | --- | --- |
| `feature/*`, `bugfix/*`, `refactor/*`, `test/*`, `docs/*`, `chore/*` | `milestone/*` | Implementação e integração de issues. |
| `bugfix/*`, `test/*`, `docs/*`, `chore/*` | `release/*` | Ajustes estritamente necessários à versão em estabilização. |
| `main` | `milestone/*` ou `release/*` | Sincronização da base estável. |
| `milestone/*` | `main` | Promoção individual homologada. |
| `milestone/*` | `release/*` | Composição de versão homologada. |
| `release/*` | `main` | Promoção de versão estabilizada. |
| `hotfix/*` | `main` | Correção urgente da versão estável. |

Use `milestone/<IID>-<slug>` com o IID do GitLab no projeto, não o ID global, número ordinal de uma lista ou versão. Use slug curto, ASCII, minúsculo e separado por hífens; preserve o nome após sua criação. Use `<tipo>/<IID>-<slug>` para issues e `release/vMAJOR.MINOR.PATCH` somente para estabilização/composição de versão definida. Alterações necessárias à preparação de uma release seguem branch de trabalho e MR específicas para a release, não push direto. Não integre milestones entre si como rotina.

Crie a milestone a partir da referência remota estável atualizada, mediante autorização e proteção confirmada; crie cada branch de issue a partir da referência remota da milestone correspondente. Reutilize branches existentes somente com associação inequívoca e base verificada. Registre a branch de destino conforme a configuração local de governança e das verificações dependentes de delta do projeto. Sincronize milestones com a main por MR humana após mudanças relevantes na base e antes da promoção. Preserve a ancestralidade nas sincronizações e promoções (sem squash); não habilite remoção da origem em MRs de sincronização da main. O squash de uma issue segue a política do projeto. Preserve a política de trabalho simultâneo do projeto: branches paralelas não autorizam múltiplas issues ativas automaticamente.

## Preflight

- [ ] Projeto, remote, origem/destino, IID da milestone quando aplicável, proteções e governança executável confirmados.
- [ ] Issue, iniciativa, milestone, dependências e Definition of Ready de [issues.md](issues.md) verificados.
- [ ] Escopo, autorização e política de trabalho simultâneo confirmados.
- [ ] Branch atual, HEAD, referências remotas, diff staged e unstaged e arquivos não rastreados inspecionados.
- [ ] Branches e MRs existentes da entrega consultadas.
- [ ] Ausência de conflitos com trabalho alheio; commits locais não publicados identificados e preservados.
- [ ] Skills, convenções, ferramentas e verificações pertinentes identificadas.

Atualize referências remotas quando autorizado e confirme a base pretendida. Não use uma branch local adiantada ou divergente como base sem decisão explícita. Ao alterar o destino de uma MR, preserve commits e valide novamente a governança, as referências e as proteções. Se faltar evidência necessária ou capacidade segura para a próxima operação, interrompa nesse ponto antes de alterar o estado da entrega.

## Início e retomada

1. Apresente estratégia, impactos, verificações previstas e alcance da autorização. Uma autorização vigente para o ciclo dispensa nova confirmação das operações compreendidas; caso contrário, obtenha a autorização faltante.
2. Crie ou selecione a branch de trabalho conforme as convenções, a partir do destino atualizado ou da base acordada. Reutilize trabalho existente somente após verificar sua identidade, conteúdo e base; não misture entregas. Para Research sem código, siga [issues.md](issues.md) sem criar branch artificial.
3. Confirme a preparação e associe o responsável acordado, atualizando a issue para In Progress. Na retomada, reconcilie issue, branch, commits, MR e pipeline existentes antes de repetir ações.

## Implementação

1. Consulte as skills técnicas pertinentes. Implemente a menor solução correta; preserve contratos e fronteiras arquiteturais e atualize testes, schemas, ajuda e documentação afetados.
2. Execute verificações incrementais conforme [validation.md](validation.md), sem alterar trabalho não relacionado.
3. Reavalie o escopo diante de divergências. Trate regressões da entrega na mesma issue; proponha trabalho independente separadamente.

## Integridade local e remota

Uma branch remota criada por API não altera a branch do workspace. Um commit remoto não inclui automaticamente os arquivos editados localmente. Confirme checkout, base, conteúdo e identidade do projeto antes de editar, validar ou publicar. Utilize Git local ou mecanismo autorizado equivalente; se não houver capacidade segura de checkout, commit ou sincronização, interrompa no ponto afetado e solicite a ação humana mínima. Não simule operações Git por edição de metadados, não copie diffs parciais como commits completos e respeite os limites de push do SKILL.md.

## Critérios de conclusão

- [ ] Issue, branch e base correspondem à entrega autorizada.
- [ ] Implementação e testes/documentação afetados atualizados.
- [ ] Alterações não relacionadas preservadas; riscos e desvios conhecidos.

## Continuidade

Execute [validation.md](validation.md). Se houver conflito, dependência ou mudança relevante de contrato, retorne à definição do escopo antes de continuar.

## Fontes oficiais

- [Branches](https://docs.gitlab.com/user/project/repository/branches/)
- [Git](https://git-scm.com/docs)
