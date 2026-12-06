# Validação

`python acceptance/verify_package.py` valida bytes, caminhos e cobertura R01–R59. Não valida software corporativo.

O contrato visual em visual_contract.json é o baseline para os testes do candidato. Reproduza referencia/test_preview.py em workspace temporário para preservar screenshots congeladas; ele valida o protótipo original. Adapte os testes aos seletores reais do candidato, capture mesmas dimensões, tema e estado, compare regiões e pixels com justificativas registradas. Valide teclado, contraste, busca, contexto, navegação, acesso, build/base path e Impeccable conforme prompt. Não trate resultado do protótipo como homologação da UI. Scripts do laboratório estão em ../laboratorio/. Preserve outputs originais ao reexecutar.
