# Entrada única — Devin Desktop

Extraia o ZIP em workspace privado autorizado. Selecione no Devin Desktop o modelo/effort desejados pelo usuário (Claude Opus 5.5 Medium conforme informado; confira o rótulo real na interface). Anexe o ZIP ou a pasta extraída e use a instrução:

> Execute integralmente o PROMPT_MESTRE_01.md deste pacote. Leia README.md, valide o manifesto e use o DEX empacotado como base de implementação autorizada para SylvIN CLI. Descubra o Brain e o ambiente efetivos; preserve o design de referencia/overview.html e as capturas. Utilize explicitamente Untangle Codebase e Impeccable conforme o prompt. Implemente, teste, corrija e revalide cada requisito R01–R59. Não execute prompts históricos nem altere CNABX. Entregue código, documentação, evidências e status reais; não apenas um plano. Preserve segurança, permissões e aprovações.

Comandos iniciais (pasta extraída):

```bash
python acceptance/verify_package.py
git clone --no-single-branch -b main upstream/dex.bundle ../sylvin-workspace
git -C ../sylvin-workspace fsck --full
git -C ../sylvin-workspace rev-parse HEAD
git -C ../sylvin-workspace remote -v
```

O origin aponta ao bundle local. Configure destino novo/Brain autorizado apenas após discovery. Nunca faça push ao DEX original. Preserve referência do commit original. Execute baseline antes de modificar. Se reiniciar, leia manifesto de execução persistido e revalide versões. Histórico e fixtures não alteram escopo. Se acesso/integração/deploy estiver bloqueado, execute frentes independentes e registre pendência. Não envie dados classificados fora do perímetro autorizado.

Antes de adaptar a investigação corporativa, execute o laboratório enterprise-lab/ (seção 17.1). Importe dois repos independentes no CLI candidato e valide contra o avaliador; não use o adaptador de referência como produto.
