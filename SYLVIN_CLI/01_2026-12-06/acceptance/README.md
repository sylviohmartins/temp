# Validação

`python acceptance/verify_package.py` valida bytes, caminhos e cobertura R01–R63. Não valida software corporativo.

O contrato visual em visual_contract.json é o baseline para os testes do candidato. Reproduza referencia/test_preview.py em workspace temporário para preservar screenshots congeladas; ele valida o protótipo original. Adapte os testes aos seletores reais do candidato, capture mesmas dimensões, tema e estado, compare regiões e pixels com justificativas registradas. Valide teclado, contraste, busca, contexto, navegação, acesso, build/base path e Impeccable conforme prompt. Não trate resultado do protótipo como homologação da UI. Scripts do laboratório estão em ../laboratorio/. Preserve outputs originais ao reexecutar.

Execute test_decisions.py e check_decisions.py conforme seção 17.4. Checker estrutural não prova veracidade. Plano: id, requirements [{id,criteria:[{id,mandatory}]}]; relatório: plan_id, version, security_regression, requirements [{id,decision,state,analysis,reason,evidence,alternative,impact,next_action quando negativo,criteria:[mesmos campos + expected,observed,version quando aprovado]}]. Cada requisito deve ser subdividido conforme escopo descoberto; não basta um critério genérico por ID.
