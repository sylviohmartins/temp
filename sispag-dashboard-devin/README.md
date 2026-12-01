# SISPAG — pacote de evolução de dashboard QAS

Proposta metodológica pública, sem dados corporativos. Use somente em ambiente autorizado.

## Começar
Use `START-HERE.md` na sessão existente, substituindo o caminho da pasta extraída. O agente deve integrar os artefatos ao ambiente, não simplesmente copiá-los.
Entregue ao Devin a URL desta pasta e peça que leia PROMPT.md e todas as skills antes de alterar a análise existente. Os arquivos SKILL.md são instruções portáteis, não pressupõem instalação automática ou suporte a um formato nativo específico do Devin. Se houver mecanismo oficial de skills/knowledge/playbooks disponível na organização, adapte e registre sua configuração.

## Estrutura
- PROMPT.md — missão, sequência de execução e critérios de conclusão.
- skills/discovery/SKILL.md — investigação de tabelas, semântica e relações.
- skills/domain-metrics/SKILL.md — CNAB, RIC, retorno e catálogo gerencial.
- skills/athena/SKILL.md — SQL, desempenho, granularidade e qualidade.
- skills/design-system/SKILL.md — extração fiel do PPT e UX gerencial.
- skills/quicksight/SKILL.md — implementação segura, datasets e experiência.
- skills/validation/SKILL.md — verificação, auditoria adversarial e entrega.
- templates/REGISTROS.md — modelos de documentação persistente e evidências.

## Separação semântica
Trate retorno de inclusão e retorno de efetivação como fluxos externos distintos e RIC como artefato de consulta interna, sujeitos à confirmação de contratos autorizados. Separe transmissão, confirmação de recepção, disponibilização e consulta; nunca some esses estados como um único indicador de entrega.

## Integração e lifecycle (obrigatório)
- `skills/brain-integration/SKILL.md`: analisar, adaptar, instalar e comprovar uso das capacidades no Sylvins Brain autorizado; não copiar cegamente.
- `skills/docs-lifecycle/SKILL.md`: dashboard único, Docs-as-Code, execução, manutenção, CI e continuidade.
- `templates/PROJECT-MANIFEST.example.json`: manifesto ilustrativo a adaptar ao schema existente, nunca executar sem configurar e validar.
- Gates G9–G11 complementam G0–G8. Um único dashboard canônico por ambiente, produtos via filtros/dimensões.

## Automação reutilizável
- `skills/cli-engineering/SKILL.md`: criar/evoluir CLI canônico, instalado, testado e versionado, com automação AWS por API/SDK e browser autorizado somente para lacunas.
- Gate G12 complementa G0–G11; comandos reutilizáveis, outputs compactos, estado e cache seguro reduzem trabalho repetido.

## Segurança
Este repositório é público. Não publique PPT, dados ou metadados internos, schemas reais, exemplos de clientes, credenciais, URLs privadas, ARN, IDs de conta, resultados de consultas, screenshots ou exportações do QAS aqui. Registre descobertas apenas no repositório/workspace corporativo aprovado, com controle de acesso. A execução em QAS requer autorização e limites de custo. Não use produção.

## Referências públicas
- Athena metadata: https://docs.aws.amazon.com/athena/latest/ug/querying-glue-catalog.html
- Athena EXPLAIN: https://docs.aws.amazon.com/athena/latest/ug/athena-explain-statement.html
- QuickSight definitions: https://docs.aws.amazon.com/quicksight/latest/APIReference/API_DescribeDashboardDefinition.html
- Asset bundles: https://docs.aws.amazon.com/quicksight/latest/developerguide/assetbundle-export.html
- Manual público SISPAG (verificar versão aplicável): https://download.itau.com.br/bankline/SISPAG_CNAB.pdf
