> Artefatos de prova de conceito histórica, preservados como insumo. A autoridade é PROMPT_MESTRE_01.md atual na raiz; não execute revisões históricas como novas missões. Resultados da rodada 1.7 em qualification-lab/evidence/.

# CNABTrace — Laboratório sintético inicial

Este material é uma prova de conceito local, independente do CNABX, para orientar a implementação pelo agente. Não é uma integração corporativa, ferramenta forense certificada ou versão pronta para produção. Os casos, entidades, grupos, arquivos e logs são fictícios. Não use anexos de clientes ou documentos não confiáveis neste harness: os parsers ilustrativos não possuem todo o isolamento necessário à produção.

## Reproduzir

Ambiente de referência: Python 3.13, Chromium 144.0.7559.96, Playwright 1.57.0, pypdf 5.9.0, Pillow 12.3.0, Tesseract 5.5.0 com idiomas eng e por, FFmpeg 7.1.5. Instale dependências apenas por mecanismos aprovados e com versões compatíveis; não desative controles de segurança. O browser é Chromium instalado no sistema, identificado pelo executável `chromium`. Os arquivos sintéticos prontos estão em `fixtures/`; não é necessário regenerá-los.

```bash
python -m venv .venv
# Ative o ambiente conforme seu sistema.
python -m pip install -r requirements.txt
python lab.py selftest
python async_lab.py
```

Os testes recriam arquivos **sintéticos** em `output/`, inclusive `cases.sqlite`. Não use esse diretório para dados reais. O teste completo necessita Chromium/Playwright, FFmpeg, Tesseract eng+por e fontes/recursos disponíveis. O modo opcional `python lab.py selftest --regenerate` usa também reportlab, python-docx, python-pptx e o ambiente que disponibiliza `artifact_tool` para gerar o XLSX. A reprodução normal não requer esses geradores. A extração avulsa demonstrativa, somente para fixtures conhecidas, é `python lab.py extract fixtures/note.txt`.

## Evidências incluídas

- `output/results.json`: resultados da suíte de extração, coleta, correlação, persistência e renderização local (41 verificações).
- `output/async_results.json`: testes separados de persistência de jobs, polling local, deduplicação, retomada de checkpoint e cancelamento (13 verificações).
- `output/api.json`, `output/browser.json`: registros coletados por caminhos diferentes. A API é HTTP loopback; o browser lê e interage com um DOM sintético offline. Compare campos, anotações e nomes dos anexos, não hashes do browser.
- `output/extractions.json`: extrações com hash, localizadores, estado e warnings. Imagem e vídeo são parciais por definição; o vídeo de 1 segundo usa apenas o primeiro frame e não tem ASR. Os testes de Office verificam conteúdo simples, não fidelidade integral do formato.
- `output/dossiers/`: cinco dossiês, timeline e rascunho determinístico; resultados de diagnóstico são regras de fixture, não saídas de LLM ou investigações reais.
- `output/cases.sqlite`, `output/run_events.json`: armazenamento ilustrativo de casos/runs/eventos. A idempotência aqui testa restrição de unicidade, não exactly-once distribuído.
- `output/dashboard.html`, `dashboard.png`, `dashboard-mobile.png`: snapshot local responsivo, detalhes expansíveis; números derivados dos casos. Não é portal autenticado nem interface ao vivo.
- `async_lab.py`: demonstra progresso observado via leituras separadas do SQLite, execução local em thread, interrupção simulada após checkpoint e retomada; sem leases distribuídos ou efeitos remotos.

## Resultados e limites

A API simulada coletou cinco incidentes, cinco anotações e 11 anexos em três páginas. O DOM offline coletou os mesmos campos/anotações/nomes. Os bytes dos anexos HTTP foram comparados aos hashes dos originais. Navegação Chromium ao HTTP local foi bloqueada por política (`ERR_BLOCKED_BY_ADMINISTRATOR`); o download no DOM offline também não disponibilizou evento dentro do timeout. Não se tentou burlar a política. Portanto o teste real de HTTP/browser, equivalência de downloads e formulários/ACL da instância ServiceNow continua pendente. Não comparar tempos das duas modalidades como benchmark, pois os transportes não foram equivalentes. Não houve conexão com ServiceNow, Brain, AWS, Datadog, Git corporativo ou modelo LLM; não houve escrita externa. MSG, Office binário legado, ASR e imagens/diagramas complexos permanecem para implementação e testes. Os negativos exercitam controles ilustrativos, não constituem pentest nem garantia de segurança de parser. Não há configuração declarativa implementada, orquestração distribuída ou integração real neste protótipo: são requisitos do prompt mestre.

## Próxima rodada no agente

Leia o prompt mestre independente anexado. Descubra Brain e o ambiente real, execute as fases e valide todos os R01–R41 no nível de evidência adequado. Não use os resultados locais como homologação do ambiente corporativo. Reutilize o laboratório criticamente, expanda fixtures e mantenha o avaliador/gabarito separado da entrada em trials independentes. Não modifique CNABX. Não publique dados, artefatos ou segredos corporativos em repositório público. A decisão de nome, tecnologias, instalação, deploy e ações no ServiceNow está sujeita ao contexto e à autorização.


## Revisão 1.1 — SylvIN CLI e CNABTrace

O novo prompt mestre amplia a rodada 01, mantendo o CNABX independente. Execute também:

```bash
python collaboration_lab.py
```

A suíte nova executa 44 verificações locais: 12 solicitações concorrentes em threads para o mesmo caso, admissão transacional em SQLite, 11 acompanhamentos de uma execução, lease/heartbeat/fencing com relógio simulado, reserva de orçamento em unidades sintéticas, isolamento por escopo ilustrativo, travessia de relações, gates de reuso e audiência, cálculo de latência/taxa de erro/logs por request. O exemplo `output/example_case_v11/` demonstra organização estável por caso, participantes, vínculos, artefatos com hashes e rascunho separado. `output/collaboration_results.json` contém os resultados. Os testes assíncronos anteriores (13) foram reexecutados, os resultados da primeira suíte (41) foram preservados da revisão 1.0; nenhuma dessas suítes valida o ambiente corporativo.

A autenticação é sintética, o relógio é simulado, o banco é local e não há chamadas a modelos de IA. O ledger não mede tokens reais e não garante exactly-once. O exemplo de dossiê não implementa ACL ou integração. Não houve validação de DynamoDB, API/browser ServiceNow real, Brain, PRD/QAS, LLM, Impeccable, portal ao vivo, análise de dumps reais ou do futuro repositório de referência. O prompt exige validação adicional no agente autorizado.
