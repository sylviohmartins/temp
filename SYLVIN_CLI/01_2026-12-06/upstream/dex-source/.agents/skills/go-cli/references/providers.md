# Providers

## Organização

- Represente cada integração concreta por responsabilidades coesas.
- Organize arquivos por assuntos relacionados, não por método isolado.
- Mantenha autenticação, transporte e tradução de respostas dentro da integração.
- Separe subpacotes somente quando houver responsabilidades independentes.
- Mantenha providers independentes de apresentação, formulários e decisões operacionais do consumidor.

Exemplo ilustrativo:

```text
providers/
└── platform/
    ├── client.go
    ├── auth.go
    ├── deploy.go
    ├── rollback.go
    └── deploy_test.go
```

## Capacidades e contratos

- Defina interfaces proporcionais às operações consumidas.
- Diferencie capacidades obrigatórias e opcionais.
- Leitura não implica escrita; consulta não implica autorização para mutações.
- Verifique capacidades antes de disponibilizar recursos operacionais. Feche recursos incompatíveis.
- Registre integrações suportadas de maneira explícita.
- Não simule capacidades que a plataforma não oferece.
- Mantenha políticas de autorização e coordenação na responsabilidade apropriada do domínio.

## Comunicação externa

- Consulte documentação oficial e a versão efetivamente utilizada.
- Respeite autenticação, permissões, paginação, limites e contratos da plataforma.
- Valide a identidade remota conforme o protocolo.
- Defina timeouts, cancelamento e propriedade dos recursos.
- Utilize retries somente quando a operação e suas condições permitirem repetição segura.
- Não presuma rollback transacional ou recuperação automática sem suporte comprovado.
- Preserve causas úteis de falhas sem divulgar credenciais ou payloads privados.

## Testabilidade

Substitua fronteiras externas em testes determinísticos. Verifique respostas inválidas, autenticação, limites, cancelamento, falhas parciais e ciclo de vida dos recursos. Execute integrações reais somente em ambientes e escopos autorizados.
