# SylvIN CLI — rodada 01 · 06/12/2026 · revisão 1.7

**Único prompt atual:** [PROMPT_MESTRE_01.md](PROMPT_MESTRE_01.md). Leia [agent/START_HERE.md](agent/START_HERE.md).
O pacote tem uma única base DEX: milestone/25-tui-foundation, commit ad97cb577894a37eb9adfe5ef418b7b4fda33758. Não há histórico DEX multibranch, versões antigas ou prompts anteriores dentro da rodada ativa. A autorização de adaptação foi declarada pelo proprietário; preserve segurança e direitos de terceiros.

| Caminho | Finalidade |
|---|---|
| upstream/dex-source/ | Único snapshot DEX autorizado |
| upstream/SELECTION.json e PROVENANCE.md | Origem e seleção encerrada |
| referencia/ | Baseline visual, perfis, testes; notas DEX históricas apenas como evidência |
| laboratorio/ | Laboratórios anteriores e resultados sintéticos |
| enterprise-lab/ | Dois repos fictícios, diagramas, perfis, fixtures, avaliador |
| knowledge/AI_MASTERY_DECISIONS.md | Síntese seletiva do anexo AI Mastery |
| hosting/ | Pages e fallback visual |
| acceptance/ | Integridade, contrato visual, checker de decisões e testes |
| MANIFEST.json | SHA-256 do pacote |
Execute python -B acceptance/verify_package.py e python -B acceptance/test_decisions.py. Congele plano de 66 requisitos; analise cada subcritério, decida, implemente quando aplicável, valide e registre recusas/pendências. Os bundles do enterprise-lab são apenas repositórios de teste, não alternativas do DEX. Não reexecute benchmarks históricos indiscriminadamente. Resultados sintéticos não homologam integração real. CNABX permanece independente.

[Protocolo SylvIN — contrato e laboratório](protocol-lab/README.md): numeração global de cases e runs, sem reset, DV e concorrência.

## Homologação 1.7

[Qualification Lab](qualification-lab/README.md) contém patch Go experimental, avaliador 3 ambientes, resultados e [cobertura](qualification-lab/COVERAGE.md). O prompt é a fonte de verdade. Leia acceptance/minimum_contract.json (133 mínimos) e check_qualification.py; nenhum requisito do produto inteiro está homologado. Preserve design e snapshot.
