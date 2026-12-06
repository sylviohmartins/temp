# Revisão de cobertura — rodada 01 v1.7

Nenhum requisito do produto completo é homologado por este laboratório. PARTIAL = existe evidência de um recorte, não de toda a obrigação; BLOCKED = falta ambiente/integração autorizada para o resultado exigido; PENDING = implementação ainda não realizada. Referências históricas não são reexecução. A matriz mínima em ../acceptance/minimum_contract.json é uma base, não teto de cobertura.

| ID | Estado | Evidência / análise | Próxima ação |
|---|---|---|---|
| R01 | PARTIAL | snapshot fixado e patch restrito à pasta SylvIN | descobrir Brain e responsáveis reais |
| R02 | PARTIAL | comando Cobra executado, JSON validado e suíte legada verde | paridade de flags, schemas, exit codes e branding final |
| R03 | PARTIAL | configuração JSON estrita, mapeamento distinto e policy negativa | integrar YAML v5 e política do Brain |
| R04 | PARTIAL | identidade por ticket/escopo/correlação; colisões negativas | tipos multimodais, CNPJ e desambiguação completa |
| R05 | PARTIAL | evidência histórica de extração simples | homologar parsers no CLI, fidelidade e localizadores |
| R06 | PARTIAL | fixtures históricas OCR/frame/EML | ASR, MSG, formatos restantes e cobertura |
| R07 | PARTIAL | os.Root, limite, rejeição de path e JSON duplicado | sandbox, scanner, bomb, macro e MIME |
| R08 | BLOCKED | HTTP sintético paginado, não API ITSM real | descobrir ACL/campos/anexos na instância autorizada |
| R09 | BLOCKED | DOM offline histórico, download não comprovado | browser autenticado real e comparação de bytes |
| R10 | PARTIAL | paginação bounded e loop rejeitado | lista incremental, watermark e checkpoint |
| R11 | PARTIAL | arquitetura mapeada, ausência e serviço desconhecido tratados | grafo de dependências e corroborar owners reais |
| R12 | PARTIAL | Git real local e commit implantado sintético divergente | metadata e binário realmente implantado |
| R13 | BLOCKED | HTTP de logs/eventos fictício; falhas e paginação testadas | Datadog provider, retenção e expansão reais |
| R14 | BLOCKED | sem conexão AWS nesta rodada | identidade, versão S3 e downloads autorizados |
| R15 | BLOCKED | SQLite histórico, não Athena | workgroup, parâmetros, custo e API real |
| R16 | BLOCKED | mesh fictício anterior | contratos e histórico real |
| R17 | PARTIAL | escopo/correlação, timeline, repetição e falha tardia | trace/span, relógios e causalidade real |
| R18 | PARTIAL | rótulos em 124 jornadas, ambiguidades bloqueadas | regra de negócio real, esperado e julgamento independente |
| R19 | PARTIAL | JSON candidato e referência SQLite separada | persistência integrada, artefatos originais, export e audit |
| R20 | PARTIAL | testes históricos de reuso e relações | memória no produto, isolamento e revisão temporal |
| R21 | PARTIAL | zero LLM no recorte determinístico, sem chamadas no código | trials reais de modelos, schemas de tool e custo |
| R22 | PARTIAL | suite local assíncrona separada | worker integrado e recuperação distribuída |
| R23 | PENDING | contrato documentado, sem agenda candidata | implementar schedule, dedup e checkpoints |
| R24 | PARTIAL | rascunho PT-BR limitado e protótipo histórico | relatórios completos, UI dinâmica e links autorizados |
| R25 | BLOCKED | servidor sintético read-only; nenhum submit | formulários e readback em sandbox autorizado |
| R26 | PARTIAL | path escape, URL externa, redirect, injection e isolamento sintético | threat model, autenticação real, ACL, secrets, retenção |
| R27 | BLOCKED | patch local, nenhum deploy | ADR QAS/SSO/IaC e piloto autorizado |
| R28 | PARTIAL | harness 3 ambientes, falha identificada e duas sementes | holdout independente real e trials de IA |
| R29 | PARTIAL | pacote e instruções reproduzíveis | docs geradas e handover Brain |
| R30 | PARTIAL | todos IDs revisados; checker e matriz | validar artefatos de execução completa no alvo |
| R31 | PARTIAL | DEX/Cobra e feature experimental | Brain, demais capacidades, TUI e GMUD |
| R32 | PARTIAL | relações históricas simuladas | mapear PI e related lists efetivas |
| R33 | PARTIAL | reuso testado em laboratório histórico | integração e políticas reais de paliativo |
| R34 | BLOCKED | browser offline anterior, sem SSO | descobrir mecanismo existente e sessão autorizada |
| R35 | PARTIAL | dossiê e protocolo em provas separadas | entidades integradas, participantes, ACL e histórico |
| R36 | PARTIAL | coordenação SQLite e testes concorrentes separados | store distribuído, fencing e recuperação |
| R37 | BLOCKED | ADR conceitual, não permissões reais | validar residência, identidade e trânsito |
| R38 | PARTIAL | rascunho reduzido sem instrução maliciosa | templates e campos reais, handoff e revisão |
| R39 | PARTIAL | teste de métricas histórico, tempos medidos no novo lab | dumps/JVM/DB e fontes reais |
| R40 | PARTIAL | zero IA no recorte e orçamento sintético histórico | medir modelos reais e cache integrado |
| R41 | PARTIAL | protótipo visual e resultados históricos | painel com estado persistido, Impeccable e autenticação |
| R42 | PARTIAL | snapshot único, build/teste/vet reais | revalidação no runtime autorizado e dependências |
| R43 | PARTIAL | convenção definida; binário experimental ainda usa marca DEX | migração completa e testes de distribuição |
| R44 | PARTIAL | 3 perfis JSON com campos e vocabulário diferentes | integração YAML v5 e docs de squad completas |
| R45 | PENDING | catálogo definido em prompt e protótipo | implementar registry e descoberta Brain |
| R46 | PENDING | branch TUI tem fundação, não UI funcional | implementar TUI/paridade e testes PTY |
| R47 | PARTIAL | build VitePress histórico e referência existente | atualizar portal, gerar docs e testar candidato |
| R48 | PARTIAL | design e contraste históricos preservados | aplicar Impeccable e reaudit de UI real |
| R49 | BLOCKED | alternativas Pages documentadas | validar hospedagem, acesso e política corporativa |
| R50 | PARTIAL | proveniência, patch aplicável e regressão real | ADRs finais de cada capacidade e integração |
| R51 | PARTIAL | patch sobre snapshot único, upstream intacto | renomear e migrar produto integralmente |
| R52 | BLOCKED | coleta HTTP local não é Datadog | provider real e testes de contrato/integração |
| R53 | PARTIAL | leitura SKILL.md e análise manual de fronteiras | execução nativa no Devin se disponível e revisão independente |
| R54 | PARTIAL | capturas originais preservadas | regressão visual do candidato real e Impeccable |
| R55 | BLOCKED | estratégia e build original histórico | pipeline e deploy do alvo |
| R56 | PARTIAL | pacote com patch, checks e manifestos | execução efetiva no Devin e verificação do runtime |
| R57 | PARTIAL | executável real, perfis mínimos e repos temporários | onboarding automatizado/discovery e perfil gerado |
| R58 | PARTIAL | arquitetura ausente, serviço desconhecido e drift testados | diagrama completo/reconciliação corporativa |
| R59 | PARTIAL | 124 jornadas de binário experimental em três ambientes | avaliar produto integral e holdout independente |
| R60 | PARTIAL | síntese AI Mastery e recorte determinístico | experimento comparativo real de contexto/grafo e tokens |
| R61 | PARTIAL | frentes sequenciais, não subagentes reais | delegação autorizada e QA independente |
| R62 | PARTIAL | gate ampliado com mínimos e hashes | rodar sobre execução real completa |
| R63 | PARTIAL | registry SQLite, 200 concorrências e DV | integrar Go/store institucional, restore e fencing |
| R64 | PARTIAL | três ambientes, 2 sementes, patch reproduzido | holdout externo e candidato integral |
| R65 | PARTIAL | checker e negativos sintéticos | aplicar gate a evidências reais, revisão independente |
| R66 | PARTIAL | latência local e contagem de HTTP medidas | baseline comparável e custo/tokens reais |
