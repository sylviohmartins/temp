# SylvIN CLI — pacote de referência, revisão 1.2

Este diretório preserva a referência visual/schemas da revisão 1.2. Execute exclusivamente o Prompt Mestre 01 atual da raiz do pacote; este README histórico não altera o escopo. A revisão 1.1 permanece somente como registro histórico de laboratório, não como segunda instrução a executar. CNAB é um perfil, não uma marca. Nenhum artefato privado do DEX foi redistribuído.

- `DEX_BASELINE.md`: inspeção e execução real da referência no Predator, incluindo limitações.
- `DESIGN.md` e `NAMING.md`: especificações candidatas com justificativas e gates.
- `overview.html`: protótipo documental independente, com tema, filtro, busca e seleção de contexto; comandos propostos, não ferramenta implantada.
- `preview-*.png`, `preview_results.json`, `test_preview.py`: visual e 42 verificações (10 pares de contraste e 32 verificações de interação/layout em DOM offline). Navegação file:// bloqueada no Chromium local; teste por conteúdo sintético diretamente fornecido ao DOM, sem navegar para sistemas restritos. Não prova publicação, acessibilidade integral ou aplicação da skill Impeccable.
- `profile.schema.json`, `profiles/`, `test_profiles.py`, `profile_results.json`: 2 perfis fictícios e 16 verificações de schema, referências e política. Não são a configuração real do Brain, nem prova de comportamento do futuro CLI. Cada perfil possui arquivos estruturados ilustrativos; schemas de conteúdo completos, integração e implementação ainda exigidos no agente.
- `historico_laboratorio_v1_1.zip`: os experimentos anteriores preservados, incluindo 98 verificações locais reportadas; nome CNABTrace é apenas identidade histórica. O prompt antigo contido ali está supersedido. Não execute a revisão 1.1 como tarefa separada.

## Reproduzir a revisão visual e de perfis

Python 3 com `playwright`, Chromium (`/usr/bin/chromium` no ambiente de referência, adaptar executável ao runtime aprovado), `pyyaml` e `jsonschema`:

```bash
python test_profiles.py
python test_preview.py
```

Os testes não acessam serviços corporativos. O site HTML é offline. As capacidades, TUI e integração com Brain deverão ser implementadas/homologadas pelo agente no ambiente autorizado. O DEX original funciona em Linux/WSL; não foi adaptado para Windows nativo. Não publique dados reais, código privado ou credenciais. Impeccable e REA não foram executados nesta rodada.
