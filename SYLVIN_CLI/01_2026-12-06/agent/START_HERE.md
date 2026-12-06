# Início da execução

Extraia o pacote em workspace privado autorizado. Selecione o modelo/effort solicitado conforme disponibilidade no runtime. Leia PROMPT_MESTRE_01.md e agent/INPUTS.json. Descubra o Brain e o ambiente efetivos; não reabra a seleção da base de código.

> Execute integralmente o PROMPT_MESTRE_01.md. Valide a integridade do pacote, utilize a base única identificada em agent/INPUTS.json, preserve o design e os contratos, aplique os procedimentos de refatoração e auditoria de interface previstos. Implemente e teste as capacidades, execute o mesmo candidato em três ambientes e avalie todos os R01–R66 e seus subcritérios. Registre decisões, resultados, evidências, limitações e alternativas; corrija e revalide. Não altere CNABX.

Verificação inicial, a partir da raiz do pacote:
~~~sh
python -B acceptance/verify_package.py
python -B acceptance/test_decisions.py
python -B acceptance/test_qualification.py
~~~

Resolva o caminho da base por agent/INPUTS.json e copie para workspace novo separado. Congele plano com acceptance/minimum_contract.json (166 mínimos); não remova critérios nem rebaixe evidência. Execute os laboratórios e o produto real conforme o prompt. Utilize o patch experimental quando compatível, não como substituto da implementação. Organize especialistas A–F e registre fallback se não houver delegação real. Execute os dois gates finais. Não declare homologação integral com testes parciais ou sintéticos. Consulte documentação técnica e registros legais somente quando necessários. Segurança, autorizações e critérios prevalecem.

Na etapa de redação e revisão, use agent/SKILLS.json e seção 15.2; valide R24.3 e R38.3. Não carregue a skill para diagnosticar nem o laboratório na operação. As etapas e os gates anteriores permanecem.

Roteamento e missões: seção 17.9, agent/SKILLS.json e adaptive-execution-lab/README.md. Execute python -B adaptive-execution-lab/test_policy.py; a prova local não homologa runtime ou execução distribuída. Preserve os critérios anteriores e valide os 11 adicionais no mesmo gate.

Continuidade: seção 17.10, agent/SKILLS.json e continuity-lab/README.md. Execute python -B continuity-lab/test_policy.py; os seis critérios adicionais são parte dos mesmos gates. Provas locais não homologam runtime, ACL ou coordenação distribuída.

Integração nativa: seção 17.11, agent/PROFILES.json e native-agent-lab/README.md. Execute python -B native-agent-lab/test_stage.py após validar manifesto. Geração de staging não constitui instalação ou delegação real. Os quatro critérios adicionais integram os gates existentes.


## Full Lifecycle — integração da revisão 1.13
Leia knowledge/FULL_LIFECYCLE.md e agent/FULL_LIFECYCLE.json somente quando pertinentes à classificação e integração. Os seis critérios R01.3, R60.3, R61.6, R61.7, R65.4 e R66.6 integram os gates existentes; ver também o contrato de ownership. Execute python -B acceptance/test_full_lifecycle_catalog.py para validar o insumo; não constitui execução dos agentes. Preserve escopo, autorização, contrato e baseline anteriores.

## Ownership — revisão 1.14
Leia `agent/OWNERSHIP.json` e `knowledge/OWNERSHIP.md` antes do discovery. Brain é destino canônico de skills, especialistas, regras, perfis e conhecimento extraído de anexos; CLI é repositório independente de código executável, contratos e docs próprias. Separe mudanças por repo; o pacote é handoff. Preserve os 162 critérios anteriores e valide os quatro novos mínimos (166 no total). Pages é opcional; build/preview e segurança continuam obrigatórios. Não execute a rodada durante sua preparação.
