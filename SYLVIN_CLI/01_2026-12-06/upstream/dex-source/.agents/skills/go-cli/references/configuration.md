# Configuração declarativa

## Modelo

- Utilize configuração para representar contextos, recursos, referências, capacidades e políticas.
- Diferencie entidades de negócio, ambientes, conexões e integrações conforme o domínio.
- Selecione somente capacidades implementadas e suportadas.
- Não interprete configuração declarativa como código executável arbitrário.
- Mantenha segredos em mecanismos seguros e utilize referências quando necessário.

## Validação

- Valide tipos, campos, versões e valores permitidos.
- Verifique referências, combinações, capacidades e permissões semanticamente.
- Trate campos desconhecidos e versões incompatíveis conforme o contrato; não ignore informações silenciosamente.
- Detecte ambiguidades e referências inválidas antes da execução.
- Restrinja leitura de arquivos e includes às fronteiras autorizadas.

## Resolução

- Defina e teste precedência entre defaults, arquivos, contextos, presets e opções.
- Diferencie valores ausentes, explícitos e herdados quando isso alterar o comportamento.
- Defina a semântica de substituição ou combinação de coleções.
- Preserve políticas obrigatórias independentemente de overrides.
- Não trate a existência de uma conexão ou recurso como autorização.
- Reutilize contexto conhecido, solicitando informações somente quando necessárias.
- Apresente diagnósticos sanitizados da configuração efetiva quando aplicável.

## Presets e evolução

Utilize presets para agrupar parâmetros e convenções reutilizáveis. Valide parâmetros e capacidades. Versione contratos quando houver necessidade de evolução independente. Preserve compatibilidade ou estabeleça migrações explícitas. Não apresente funcionalidades declaradas como implementadas sem evidências.

## Verificação

Cubra precedência, defaults, referências, compatibilidade, ambiguidades e políticas de segurança. Atualize conjuntamente os contratos estruturais e semânticos afetados.
