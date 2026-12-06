# Especificações de design e perfis

Use DESIGN.md, NAMING.md, overview.html e as três capturas como contratos de design e nomenclatura. Mantenha a identidade visual e valide a experiência real.

- preview_results.json e test_preview.py: resultados e verificador visual do protótipo, com 42 verificações. Reproduza em cópia temporária; DOM offline não comprova publicação ou downloads de browser.
- profile.schema.json, profiles/, test_profiles.py e profile_results.json: perfis sintéticos, schema, referências e política, com 16 verificações. Comprove o consumo efetivo de campos no CLI candidato.
- Registros técnicos anteriores estão disponíveis no mapa agent/INPUTS.json, sob demanda; não são instruções de execução.

Execute os testes com Python, Playwright/Chromium, PyYAML e jsonschema disponíveis e autorizados. Não enfraqueça isolamento ou controles do browser para passar testes. Valide portal, TUI, Impeccable e integrações no nível de evidência exigido pelo prompt.
