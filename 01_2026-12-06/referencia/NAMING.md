# Convenções de nomenclatura — SylvIN

Status: padrão candidato para ratificar no discovery do Brain. Compatibilidade com contratos existentes e restrições corporativas prevalecem; exceções documentadas em ADR.

| Categoria | Padrão | Exemplo / motivo |
|---|---|---|
| Marca | SylvIN CLI | único produto, sem prefixo CNAB |
| Executável | `sylvin` | minúsculas ASCII, sem espaços |
| Domínio de investigação | Incident Investigation / Investigação de incidentes | descreve escopo real; não promete toda a gestão ITSM |
| Perfil | `cnab`, `orders` | o contexto muda; o comando não |
| Namespace | substantivo de domínio em inglês, singular quando recurso contável; capacidade natural quando não | `incident`, `case`, `run`, `change`, `evidence`, `extract`, `performance`, `diagnostics`, `logs` (exceção coletiva; preserve aliases existentes) |
| Verbo | ação em inglês, consistente | `list`, `get`, `search`, `inspect`, `plan`, `apply`, `verify`, `watch`, `cancel` |
| GMUD | `change` / Gestão de mudanças | manter GMUD como termo de interface/alias corporativo quando necessário |
| Flags e slugs | kebab-case ASCII | `--case-id`, `incident-investigation` |
| Chaves declarativas/JSON | snake_case, salvo contrato nativo | `schema_version`, `assignment_group_ref` |
| Go | pacotes minúsculos, MixedCaps/mixedCaps | `inventory`, `RunStatus`, `caseID` |
| Recursos AWS | prefixo `sylvin-<domain>-<env>-<purpose>` quando permitido; adaptar a regras por serviço/conta e tags | `sylvin-incident-qas-coordinator`; nomes S3 globais exigem sufixo não sensível aprovado; ARN/ID preexistente nunca renomeado sem migração |
| Estados máquina | códigos estáveis em inglês | `RUNNING`, `BLOCKED`, `SUCCEEDED`; não reutilizar códigos ServiceNow como estados internos |
| Interface, mensagens, docs | português do Brasil, termos técnicos preservados | “Investigações”, “Gestão de mudanças”; saída JSON não traduz chaves |
| Código e testes | identificadores ingleses, nomes descritivos conforme linguagem; explicações em PT-BR quando útil | preservar convenções idiomáticas, não impor comentários redundantes |
| IDs | UUID/ULID ou equivalente autorizado, referência humana opcional `CASE-...`; externos preservados | nunca CNPJ, nome de cliente ou email na chave, path, tag ou log |
| Versão | SemVer para produto/contratos públicos; versão de schema independente | `v0.1.0`, `schema_version: "1.0"`; revisão do prompt não é release |
| Repositórios | lowercase kebab-case, sob owner institucional real | `sylvin-cli`; catálogo Brain referencia URL, commit, capacidades e owners |

**Regra:** nomes são definidos em registro central de capacidades/schema, com glossário, gerador de ajuda/referência e testes de drift. Proibir duplicatas semânticas `memory` vs `knowledge` ou `work` vs `run` salvo alias versionado; descobrir consumidores antes de migração. Código, config, UI, exemplos e docs devem concordar. Não criar comando apenas para preencher catálogo.
