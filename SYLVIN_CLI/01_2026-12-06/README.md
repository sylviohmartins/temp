# SylvIN CLI — rodada 01 · 06/12/2026 · revisão 1.4

**PRÓXIMO A EXECUTAR:** [PROMPT_MESTRE_01.md](PROMPT_MESTRE_01.md).

Pacote autossuficiente para Devin Desktop. Extraia o ZIP; não é necessário baixar o DEX novamente. O usuário declarou copropriedade e autorizou replicação/adaptação/transferência do DEX particular, inclusive publicação temporária no TEMP. Mudar a visibilidade ou apagar arquivos depois não desfaz cópias anteriores. Não inclua credenciais, configurações privadas, dados corporativos ou componentes de terceiros fora de licença.

## Ordem de entrada

1. Leia [agent/START_HERE.md](agent/START_HERE.md) e [PROMPT_MESTRE_01.md](PROMPT_MESTRE_01.md).
2. Execute `python acceptance/verify_package.py` (Python 3, sem dependências).
3. Abra `referencia/overview.html` e as três imagens. O design deve ser preservado.
4. Restaure o bundle DEX em diretório separado e valide a baseline. Descubra o Brain real e implemente a missão com manifesto R01–R59.
5. Utilize os laboratórios como insumos sintéticos, não como prova de homologação. Valide o ambiente corporativo separadamente.

| Caminho | Finalidade |
|---|---|
| PROMPT_MESTRE_01.md | Único prompt atual, 59 requisitos |
| agent/ | Entrada e retomada |
| upstream/dex-source/ | Fonte original, snapshot da main |
| upstream/dex.bundle | Histórico Git completo observado, 9 branches e 2 tags |
| upstream/refs.txt | Referências congeladas |
| upstream/PROVENANCE.md | Origem, autorização declarada e evidências |
| referencia/ | HTML/capturas originais, design, naming, perfis e testes |
| laboratorio/ | Fixtures, código, dossiês e resultados sintéticos |
| hosting/ | Estratégia Pages e fallback |
| acceptance/ | Verificador de pacote e contrato visual |
| archive/ | Versões históricas preservadas; NÃO executar |
| MANIFEST.json | Inventário e SHA-256 dos arquivos da rodada |

O material de referencia/ é congelado na revisão 1.2; suas notas históricas sobre direitos de reutilização foram superadas pela autorização explícita na revisão 1.4. A fonte de verdade de escopo é o prompt atual. Não confunda DEX compilado com SylvIN implementado. CNABX permanece independente.

## Laboratório de onboarding

[enterprise-lab/README.md](enterprise-lab/README.md): dois repositórios Git sintéticos completos, diagramas, perfis, incidentes, servidor local, avaliador e evidências. Execute a seção 17.1 contra o CLI candidato; o adaptador de referência não é o produto.
