# Prompt inicial — integração a partir do diretório extraído

Copie o texto abaixo para a sessão Devin já existente, substituindo apenas o diretório indicado pelo usuário. Este arquivo é instrução de entrada, não instalador executável. O agente deve adaptar os artefatos ao ambiente e utilizar apenas mecanismos autorizados.

---

DIRETÓRIO_DO_PACOTE = "<CAMINHO_INFORMADO_PELO_USUÁRIO>"

Dê continuidade ao trabalho atual. O diretório acima contém a pasta extraída do framework SISPAG (ou seu diretório pai). Use esse caminho como entrada, sem supor paths adicionais. Resolva o caminho real, confirme leitura, identifique a raiz que contém README.md, PROMPT.md e skills/ e valide o inventário, integridade e versões dos arquivos. Se ausente ou ambíguo, informe o bloqueio ou peça somente o caminho correto; não invente arquivos. Não execute arquivos arbitrários, siga guardrails corporativos.

Leia PROMPT.md, README.md, as nove skills e os templates; absorva sua semântica e compare com contexto e trabalho já realizado. Inspecione o Sylvins Brain autorizado e o projeto existente. Reutilize, estenda, consolide, adicione ou descarte artefatos conforme evidências e convenções; não faça cópia cega. Configure e instale de forma idempotente as capacidades necessárias no mecanismo real de agentes. Comprove descoberta, carregamento, execução, compatibilidade e ausência de regressão.

Crie ou evolua um CLI canônico e versionado, conforme a skill cli-engineering. Use comandos existentes primeiro. Automatize operações recorrentes reais (identidade/autenticação autorizada, Athena, QuickSight, descoberta, configuração, documentação, testes, publicação, refresh, rollback e checkpoints). Priorize APIs/SDK/AWS CLI oficiais, browser autorizado somente para lacunas reais e sem contornar autenticação. Não escreva novo script para tarefa já coberta. Prove instalação e uso com testes. Produza outputs compactos, referências, cache seguro de metadados e estado persistido para reduzir chamadas e tokens em sessões futuras.

Use essas capacidades para executar as melhorias no QAS autorizado: descobrir fontes reais, consolidar um único dashboard para todos os produtos, aplicar o PPT oficial do Design System Itaú, utilizar recursos nativos disponíveis no QS, separar retorno de inclusão, retorno de efetivação e RIC interno, validar indicadores e publicar versão canônica quando autorizado. Documente tudo como código e prepare manutenção por outros agentes. Portal somente privado/autorizado. Nunca envie dados internos, PPT, credenciais ou metadados corporativos ao repo público que originou o pacote.

Execute o ciclo investigar → adaptar → implementar → testar → corrigir → revalidar → documentar. Use gates G0–G12. Não encerre com plano ou código não testado. Registre o que foi realmente executado, bloqueios, versão/commit, caminho canônico das skills e do CLI, comandos reais de uso, evidências e próximos passos. Priorize simplicidade, reuso e valor. Não declare integração ou publicação sem prova. Se faltar acesso, continue o que for possível e explicite o limite.

---
