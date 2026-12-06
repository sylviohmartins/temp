# Validação

`python acceptance/verify_package.py` valida bytes, caminhos e cobertura R01–R66. Não valida software corporativo.

O contrato visual em visual_contract.json é o baseline para os testes do candidato. Reproduza referencia/test_preview.py em workspace temporário para preservar screenshots congeladas; ele valida o protótipo original. Adapte os testes aos seletores reais do candidato, capture mesmas dimensões, tema e estado, compare regiões e pixels com justificativas registradas. Valide teclado, contraste, busca, contexto, navegação, acesso, build/base path e Impeccable conforme prompt. Não trate resultado do protótipo como homologação da UI. Scripts do laboratório estão em ../laboratorio/. Preserve outputs originais ao reexecutar.

Execute test_decisions.py e check_decisions.py conforme seções 17.6 e 17.8. Checker estrutural não prova veracidade. Plano: id, requirements [{id,criteria:[{id,mandatory}]}]; relatório: plan_id, version, security_regression, requirements [{id,decision,state,analysis,reason,evidence,alternative,impact,next_action quando negativo,criteria:[mesmos campos + expected,observed,version quando aprovado]}]. Cada requisito deve ser subdividido conforme escopo descoberto; não basta um critério genérico por ID.

## Gate de qualificação

python -B acceptance/test_qualification.py e python -B acceptance/check_qualification.py plano.json relatorio.json diretorio-evidencias. Plano inclui contract_sha256 do minimum_contract.json, target_fingerprint, critérios mínimos id/description/mandatory/min_level inalterados, critérios adicionais conforme discovery. Relatório inclui plan_sha256 (bytes exatos do plano), target_fingerprint, mode TARGET/SYNTHETIC, versão e security_regression. Cada critério aprovado inclui tests [{kind: POSITIVE ou NEGATIVE,level: REVIEW/SYNTHETIC/CANDIDATE/TARGET,result: PASS,version,expected,observed,command,environment,artifacts:[{path relativo,locator,bytes,sha256}]}]. O negativo de TARGET pode usar CANDIDATE sandbox. Nenhum caminho externo/symlink. O teste de forma positivo usa dados fictícios rotulados; não prova verdade nem autorização. Fixe contrato e plano a partir da revisão aprovada; avalie evidência semanticamente por revisão independente, não confie em flags ou texto. O checker não autentica quem criou o arquivo; não é uma garantia contra falsificação intencional. Pendência honesta deve continuar bloqueando conclusão.

R24.3/R38.3: executar communication-lab e testes de integração da skill, revisar semanticamente os rascunhos e comprovar invocação/fallback e isolamento na execução real. Não confundir resultado literal com aprovação semântica.

Roteamento e missões: seção 17.9, agent/SKILLS.json e adaptive-execution-lab/README.md. Execute python -B adaptive-execution-lab/test_policy.py; a prova local não homologa runtime ou execução distribuída. Preserve os critérios anteriores e valide os 11 adicionais no mesmo gate.

Continuidade: seção 17.10, agent/SKILLS.json e continuity-lab/README.md. Execute python -B continuity-lab/test_policy.py; os seis critérios adicionais são parte dos mesmos gates. Provas locais não homologam runtime, ACL ou coordenação distribuída.

Integração nativa: seção 17.11, agent/PROFILES.json e native-agent-lab/README.md. Execute python -B native-agent-lab/test_stage.py após validar manifesto. Geração de staging não constitui instalação ou delegação real. Os quatro critérios adicionais integram os gates existentes.


## Full Lifecycle — integração da revisão 1.13
Leia knowledge/FULL_LIFECYCLE.md e agent/FULL_LIFECYCLE.json somente quando pertinentes à classificação e integração. Os seis critérios R01.3, R60.3, R61.6, R61.7, R65.4 e R66.6 integram os gates existentes; ver também o contrato de ownership. Execute python -B acceptance/test_full_lifecycle_catalog.py para validar o insumo; não constitui execução dos agentes. Preserve escopo, autorização, contrato e baseline anteriores.

## Ownership — revisão 1.14
Leia `agent/OWNERSHIP.json` e `knowledge/OWNERSHIP.md` antes do discovery. Brain é destino canônico de skills, especialistas, regras, perfis e conhecimento extraído de anexos; CLI é repositório independente de código executável, contratos e docs próprias. Separe mudanças por repo; o pacote é handoff. Preserve os 162 critérios anteriores e valide os quatro novos mínimos (166 no total). Pages é opcional; build/preview e segurança continuam obrigatórios. Não execute a rodada durante sua preparação.
