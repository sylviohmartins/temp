# Documentação do CLI — build e publicação condicional

Fonte documental e código no mesmo repositório SylvIN CLI; não criar repositório documental separado. Brain referencia a versão canônica sem cópia. Build/preview/testes são obrigatórios; publicação é opcional quando necessária e autorizada. A — D são caminhos de publicação apenas quando escolhida; ADR de não publicar e alternativa local/interna quando dispensável. Preserve design em todos os caminhos. Parta de upstream/dex-source/docs/ (VitePress); referência visual: referencia/overview.html e capturas.

| Caminho | Critério | Validação |
|---|---|---|
| A — Pages + workflow nativo | Runner, ações, rede, dependências e acesso aprovados | Build lockfile congelado, base path, dist, acesso |
| B — Pipeline adaptada | Falha reproduzível de runner/rede/registro | Proxy/cache/runner aprovado, mesma UI/dist |
| C — Build autorizado fora do runner | Runner não instala/compila | Hash e proveniência do dist, publicação aprovada |
| D — Alternativa estática equivalente | VitePress realmente inviável | ADR, comparação de aparência e comportamento |

Descubra instância GitHub/GitLab, workflows, runners, permissões e políticas. Use actions/configure-pages, actions/upload-pages-artifact, actions/deploy-pages nas versões aprovadas e onde suportadas; contents: read, pages: write e id-token: write conforme necessidade. Adapte em branch, teste, revise diff e revalide; não sobrescreva workflows de terceiros. Configure base VitePress a partir da URL real e use toolchain/lockfile existentes. Publique somente dist, nunca repositório completo, código-fonte, configuração real, dossiês, logs ou evidências restritas. Verifique acesso de leitor permitido e negado: repo privado não garante Pages privado. Se acesso privado não for possível, use conteúdo exclusivamente público ou hospedagem interna autorizada. Central dinâmica exige API, autenticação/ACL e storage separados.

Referências: https://vitepress.dev/guide/deploy e https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages . Não alegue implantação por build local.
