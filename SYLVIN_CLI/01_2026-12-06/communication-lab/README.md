# Laboratório de comunicação
A skill canônica está em ../skills/persuasive-communication. Este diretório contém testes, referências de avaliação, resultados e datasets sintéticos; não instalar nem carregar estes materiais no contexto operacional.

Instalação local, em projeto autorizado existente, após reconciliar o catálogo de skills:
~~~sh
python -B communication-lab/tools/install.py codex --project /caminho/projeto
python -B communication-lab/tools/install.py claude --project /caminho/projeto
~~~
Escolha apenas o runtime efetivo. O instalador não sobrescreve, não escreve no HOME por padrão e não instala dependências. Para Devin/Brain descubra o mecanismo real e use a skill canônica ou fallback manual explicitamente registrado.

Testes a partir da raiz do pacote (Python 3.10+, PyYAML para validação dev):
~~~sh
python -B communication-lab/tools/check_structure.py
python -B -m unittest discover -s communication-lab/tests -v
python -B communication-lab/benchmarks/local.py
~~~
O benchmark sobrescreve resultados locais do próprio laboratório; rode em uma cópia de trabalho, nunca altere o pacote congelado. O original source-v101-summary.json permanece separado. O validador literal mantém o contrato legado de lowercase=true quando omitido; forneça lowercase=false para comunicação normativa. Use restrict_urls apenas como diagnóstico lexical, nunca como ACL/egress. Para limites X exatos, Node e twitter-text aprovados são opcionais; sem eles, resultado provisório. Não instalar automaticamente.

Benchmark de agente: run_agents.py exige --execute, adapter autorizado e orçamento; grupos E/F recebem subconjuntos de arquivos em diretório temporário, não uma sandbox de segurança. Verifique isolamento, leitura real e ativação no runtime antes de considerar ensaio válido. Não executar contra dados reais sem permissão. Licença original preservada. Ver INTEGRATION.md para escopo e limitações.
