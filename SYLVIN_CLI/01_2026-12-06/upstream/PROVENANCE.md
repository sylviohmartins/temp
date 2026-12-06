# DEX — origem e baseline autorizado

- Origem: https://gitlab.com/nicobelle-io/nb-development/nb-tools/dex (repositório particular).
- Autorização: em 06/12/2026 o solicitante declarou copropriedade/membro e autorizou copiar, adaptar e transferir o DEX para uso como SylvIN CLI no Itaú, inclusive publicação temporária do código no TEMP. Não equivale a licença de terceiros, aprovação de produção ou liberação de dados corporativos.
- Snapshot main: 443f71f125ab521d9e23221ff643bebf7c3332e1. Branch TUI: ad97cb577894a37eb9adfe5ef418b7b4fda33758.
- Bundle: 24 commits alcançáveis, 9 branches, 2 tags; verificado via git bundle verify, clone e git fsck --full. Fonte main: 691 arquivos rastreados.
- Auditoria local de 1.548 blobs por padrões de credenciais e caminhos privados; quatro alertas em versões de testes fakeVault confirmados como valores sintéticos. Nenhuma credencial real identificada por essa verificação limitada; não é auditoria exaustiva. Sem arquivos locais não rastreados, .git/config, chaves, sessões, caches ou builds.
- Baseline no Predator: Go 1.27.4 Linux/WSL, Bun 1.4.5; go mod verify, build, help/version, go vet e go test ./... aprovados (58 pacotes, 3 sem testes) na main; testes completos também aprovados na branch TUI. VitePress 1.6.4, 45 páginas, auditoria Bun sem vulnerabilidades reportadas. TUI contém fundações/contratos, não implementação completa.
- Windows nativo não compila por dependências Linux. Correções: TMPDIR no filesystem Linux com reserva superior a 5 GiB e umask de desenvolvimento 022. Nenhum teste ou proteção relaxado.
- Não confundir baseline com integração corporativa, pipeline inteira ou SylvIN implementado. Veja ../referencia/DEX_BASELINE.md para contexto original; restrições de reutilização anteriores foram superadas pela autorização declarada.
