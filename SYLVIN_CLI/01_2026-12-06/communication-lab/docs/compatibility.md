# Compatibilidade e limitações
- Agent Skills: verificação local de nome, YAML, tamanho, referências e metadados passou; validador próprio, não certificado oficial.
- Codex: paths `.agents/skills` e interface OpenAI conforme documentação. Cópia em projeto temporário testada; CLI indisponível, invocação real não testada.
- Claude Code: paths `.claude/skills` conforme docs. Cópia em projeto temporário testada; CLI indisponível, invocação real não testada.
- ChatGPT e outros agentes: pacote portável por estrutura; importação e execução não testadas.
- Python 3.10+; utilitários principais stdlib, PyYAML apenas dev. Node e twitter-text opcionais. Ausência de parser: 50 casos de tweet têm contagem provisória.
- Validador literal admite falsos positivos e negativos (negação, sinônimos, URL complexa, capitalização de nomes desconhecidos, número de unidade). Não é corretor gramatical. Revisão semântica pelo agente/humano indispensável. Não há dados de conversão ou latência de LLM.
