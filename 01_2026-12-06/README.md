# SylvIN CLI — rodada 01 · 06/12/2026 · revisão 1.14

**Execute [PROMPT_MESTRE_01.md](PROMPT_MESTRE_01.md).** Comece em [agent/START_HERE.md](agent/START_HERE.md). O mapa [agent/INPUTS.json](agent/INPUTS.json) identifica a base única congelada e os insumos operacionais. Preserve licenças, integridade, compatibilidade e segurança.

| Insumo | Uso |
|---|---|
| agent/INPUTS.json | Caminhos, identidade da base e entradas da execução |
| referencia/ | Design, naming, HTML, capturas, contratos e perfis |
| knowledge/ENGINEERING_DECISIONS.md | Decisões de engenharia e eficiência |
| laboratorio/ | Extração, assincronismo e colaboração |
| enterprise-lab/ | Importação de projetos, arquitetura e investigação |
| protocol-lab/ | Protocolo sequencial, idempotência e concorrência |
| qualification-lab/ | Patch experimental, três ambientes, avaliador e resultados |
| hosting/ | Implantação e fallback com fidelidade visual |
| acceptance/ | 66 requisitos, 166 critérios mínimos, verificadores e testes |
| MANIFEST.json | Integridade do pacote |

Use somente os arquivos pertinentes a cada fase. Os registros de origem, referências técnicas e resultados históricos ficam disponíveis para consulta sob demanda, sem tarefas de pesquisa ou reconstrução da origem. Não reexecute versões anteriores. Não confunda fixtures ou evidências parciais com homologação. CNABX permanece independente.

A capacidade de comunicação está em skills/persuasive-communication, registrada em agent/SKILLS.json. Consulte communication-lab/INTEGRATION.md somente na fase de instalação/validação; laboratório e dados não integram o contexto de operação.

Roteamento e missões: seção 17.9, agent/SKILLS.json e adaptive-execution-lab/README.md. Execute python -B adaptive-execution-lab/test_policy.py; a prova local não homologa runtime ou execução distribuída. Preserve os critérios anteriores e valide os 11 adicionais no mesmo gate.

Continuidade: seção 17.10, agent/SKILLS.json e continuity-lab/README.md. Execute python -B continuity-lab/test_policy.py; os seis critérios adicionais são parte dos mesmos gates. Provas locais não homologam runtime, ACL ou coordenação distribuída.

Integração nativa: seção 17.11, agent/PROFILES.json e native-agent-lab/README.md. Execute python -B native-agent-lab/test_stage.py após validar manifesto. Geração de staging não constitui instalação ou delegação real. Os quatro critérios adicionais integram os gates existentes.


## Full Lifecycle — integração da revisão 1.13
Leia knowledge/FULL_LIFECYCLE.md e agent/FULL_LIFECYCLE.json somente quando pertinentes à classificação e integração. Os seis critérios R01.3, R60.3, R61.6, R61.7, R65.4 e R66.6 integram os gates existentes; ver também o contrato de ownership. Execute python -B acceptance/test_full_lifecycle_catalog.py para validar o insumo; não constitui execução dos agentes. Preserve escopo, autorização, contrato e baseline anteriores.

## Ownership — revisão 1.14
Leia `agent/OWNERSHIP.json` e `knowledge/OWNERSHIP.md` antes do discovery. Brain é destino canônico de skills, especialistas, regras, perfis e conhecimento extraído de anexos; CLI é repositório independente de código executável, contratos e docs próprias. Separe mudanças por repo; o pacote é handoff. Preserve os 162 critérios anteriores e valide os quatro novos mínimos (166 no total). Pages é opcional; build/preview e segurança continuam obrigatórios. Não execute a rodada durante sua preparação.
