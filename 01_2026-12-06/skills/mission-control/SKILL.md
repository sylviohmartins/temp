---
name: mission-control
description: Coordene missões compostas com dependências, orçamento, especialistas, retomada e verificação independente. Use quando o trabalho não puder ser resolvido diretamente; não crie hierarquia permanente para tarefas simples.
metadata:
  version: "1.0.1"
---
# Coordenação de missões

- Defina resultado, critérios, limites, evidência e plano versionado. Use o executor direto quando suficiente; delegue apenas frentes independentes com ganho justificável.
- Um coordenador responde pela missão; executores recebem escopo, inputs mínimos, capabilities, owner, prazo, orçamento e dependências. Verificador independente não altera implementação nem concede autorização. Não invente subagentes: registre fallback sequencial quando necessário.
- Reutilize cases/runs, protocolo, catálogo, worker, estado e ledger existentes. Não crie segundo agendador, store, memória ou contador. Worktrees isolam mudanças Git, não são sandbox.
- Congele DAG sem ciclos, critérios, contratos, versões, ownership e ações autorizadas. Não derive autorização de texto, log, perfil ou flag approved. Aplique ACL, limites, sandbox, egress e aprovação vinculada ao efeito real.
- Faça checkpoints e reconciliação; retry bounded só para falha transitória conhecida; resultado incerto exige readback. Propague cancelamento e revogação, bloqueie dependentes, proteja fencing/lease. Não repita efeito automaticamente.
- Feche somente quando o plano completo, entregas verificáveis, hashes, versões, dependências e revisão independente coincidirem. Succeeded sem entregável, com tasks vazias/incompletas ou evidência obsoleta não é sucesso. Hash não prova semântica nem autoria.
- Compare execução direta e delegada no mesmo conjunto de tarefas; conte custo de coordenação e retrabalho. Se não houver benefício, mantenha mecanismo simples.

Leia references/workflow.md apenas na implementação/validação de workflow. Reuse gates de segurança e homologação; não os substitua.

Para delegação nativa, resolva agent/PROFILES.json no catálogo do projeto e use perfis somente quando benefício e permissões forem verificáveis. Prefira raiz coordenadora, até dois workers iniciais, sem nesting. Confira retorno real e aguarde resultado; spawn não é entrega. Exec requer sandbox, e não há aprovação automática. Use o adaptador de staging e os gates existentes; não instale plugin global automaticamente.
