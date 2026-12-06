"""Author-designed synthetic scenarios and six meaningful contract variants per family."""
import json
from pathlib import Path
R=Path(__file__).resolve().parents[1]
# domain|audience|channel|task|facts separated by ~|reference draft|action
DATA='''tech|dev backend|WhatsApp|divulgar mapeador de código|mapeia dependências~sem alterar arquivos|mapeia dependências sem alterar arquivos; veja os impactos antes de refatorar um módulo.|testar
tech|engenheiros|LinkedIn|divulgar SDK|Java 21~licença MIT|o SDK para Java 21 tem licença MIT. avalie a integração em um projeto de teste.|avaliar
tech|devops|e-mail|propor observabilidade|logs e métricas~piloto de 7 dias|centralize logs e métricas em um piloto de 7 dias; compare o esforço de diagnóstico.|propor piloto
tech|equipe de segurança|Slack|divulgar scanner|somente análise estática~não executa código|o scanner faz somente análise estática e não executa código. use-o como uma etapa adicional de revisão.|usar
tech|analistas|X|divulgar API|JSON~limite de 60 consultas/min|a API retorna JSON e tem limite de 60 consultas/min. confira se atende ao volume da sua integração.|consultar
tech|engenheiros|README|divulgar CLI|modo dry-run~Python 3.10|a CLI exige Python 3.10 e oferece modo dry-run para revisar ações antes de aplicar mudanças.|experimentar
tech|leigos|WhatsApp|explicar backup|cópia diária~restauração manual|o backup faz uma cópia diária dos dados; a restauração manual é necessária. teste a recuperação antes de precisar dela.|testar
tech|time de dados|LinkedIn|compartilhar notebook|dados sintéticos~sem dados pessoais|o notebook usa dados sintéticos e opera sem dados pessoais. explore a análise antes de adaptar ao seu ambiente.|explorar
tech|mantenedores|GitHub|pedir contribuição|issues abertas~testes obrigatórios|há issues abertas para contribuição; os testes obrigatórios ajudam a manter a qualidade das mudanças. escolha uma tarefa.|contribuir
tech|arquitetos|e-mail|propor cache|TTL de 5 min~risco de dados desatualizados|proponho avaliar um cache com TTL de 5 min. considere o risco de dados desatualizados e meça a latência no piloto.|aprovar piloto
commercial|compradores|X|divulgar promoção|até 20%~itens selecionados|há desconto de até 20% em itens selecionados. confira os produtos elegíveis antes de comprar.|consultar
commercial|clientes|WhatsApp|oferecer assinatura|R$ 29/mês~cancelamento mensal|a assinatura custa R$ 29/mês e permite cancelamento mensal. compare o plano com seu uso antes de assinar.|comparar
commercial|lojistas|e-mail|apresentar serviço|conciliação diária~integração manual|o serviço oferece conciliação diária, com integração manual. avalie se centralizar os registros facilita sua rotina.|avaliar
commercial|compradores|X|divulgar aspirador|127 V~filtro lavável|o aspirador é de 127 V e tem filtro lavável. confirme a voltagem da sua tomada antes da compra.|confirmar
commercial|clientes|WhatsApp|responder objeção de frete|frete calculado no CEP~sem retirada|frete calculado no CEP; sem retirada. confira o total antes de decidir.|conferir
commercial|empresas|LinkedIn|oferecer SaaS|teste de 14 dias~sem cartão|experimente o SaaS em um teste de 14 dias, sem cartão. avalie se os recursos atendem à sua rotina.|experimentar
commercial|compradores|e-mail|comparar planos|plano básico R$ 40~plano completo R$ 65|plano básico R$ 40; plano completo R$ 65. compare os recursos antes de escolher.|comparar
commercial|clientes|WhatsApp|comunicar devolução|prazo de 10 dias~produto sem uso|a devolução tem prazo de 10 dias e exige produto sem uso. confira se o pedido atende às condições.|conferir
commercial|clientes|e-mail|reter sem pressão|pausa de 30 dias~cancelamento disponível|se precisar de tempo, há pausa de 30 dias; há cancelamento disponível.|decidir
commercial|compradores|X|divulgar curso pago|R$ 120~acesso por 6 meses|o curso custa R$ 120 e oferece acesso por 6 meses. confira o conteúdo antes de se inscrever.|consultar
corporate|gestores|e-mail|propor centralização de pagamentos|pendentes e rejeitados~atualização horária|centralize pendentes e rejeitados em um painel com atualização horária. proponho validar a utilidade em uma operação piloto.|aprovar
corporate|squads|Slack|incentivar compartilhamento|bibliotecas reutilizáveis~documentação mínima|criou bibliotecas reutilizáveis? compartilhe com documentação mínima para que outras squads possam testar.|colaborar
corporate|diretoria|e-mail|solicitar verba|R$ 5.000~piloto de 30 dias|solicito R$ 5.000 para um piloto de 30 dias. avaliaremos o resultado antes de ampliar o investimento.|aprovar
corporate|gestores|LinkedIn|reportar resultado|12 testes executados~3 falhas|foram 12 testes executados, com 3 falhas. os resultados ajudam a priorizar correções antes da expansão.|priorizar
corporate|operadores|Slack|comunicar incidente|serviço indisponível~sem previsão|serviço indisponível, sem previsão de retorno. acompanhe o canal de incidentes.|informar
corporate|time remoto|e-mail|convidar retrospectiva|quinta-feira~30 minutos|reserve 30 minutos na quinta-feira para discutir o que funcionou e o que podemos melhorar no próximo ciclo.|participar
corporate|RH|e-mail|propor treinamento|participação voluntária~2 horas|proponho um treinamento de 2 horas, com participação voluntária. avalie a demanda antes de reservar a agenda.|avaliar
corporate|equipe|Slack|comunicar migração|ambiente de teste~sem impacto em produção|a migração ocorre no ambiente de teste, sem impacto em produção. valide seus fluxos antes da próxima etapa.|validar
corporate|gestor|e-mail|solicitar revisão|documento preliminar~prazo sexta-feira|o documento preliminar está pronto para revisão; o prazo sexta-feira permite consolidar ajustes antes da entrega.|revisar
corporate|time|Slack|reconhecer contribuição|correção de testes~sem mudança funcional|obrigado pela correção de testes, sem mudança funcional. o ajuste ajuda a manter a suíte confiável.|reconhecer
social|estudantes|X|divulgar benefício|instituições elegíveis~verificação de matrícula|o benefício depende de instituições elegíveis e de verificação de matrícula. confira se sua instituição participa.|consultar
social|voluntários|WhatsApp|convidar mutirão|sábado~inscrição gratuita|o mutirão acontece no sábado, com inscrição gratuita. participe se tiver disponibilidade.|participar
social|leitores|LinkedIn|divulgar artigo|revisão sistemática~sem estimativa de conversão|a revisão sistemática discute frameworks de persuasão, sem estimativa de conversão. útil para selecionar hipóteses de teste.|ler
social|comunidade|X|convidar evento|online~vagas limitadas a 40|o encontro é online, com vagas limitadas a 40. confira a programação antes de se inscrever.|inscrever
social|docentes|e-mail|compartilhar material|licença CC BY~atividade de 20 minutos|o material tem licença CC BY e inclui atividade de 20 minutos. adapte à sua turma com a atribuição necessária.|adaptar
social|alunos|WhatsApp|incentivar estudo|exercícios gratuitos~sem certificado|há exercícios gratuitos para praticar, sem certificado. use-os para identificar os temas que precisam de revisão.|praticar
social|pesquisadores|e-mail|convidar revisão|dados anonimizados~participação opcional|convidamos você a revisar dados anonimizados, com participação opcional. sua análise pode ajudar a identificar limitações.|revisar
social|comunidade|X|divulgar doação|alimentos não perecíveis~até domingo|a campanha recebe alimentos não perecíveis até domingo. contribua se puder.|doar
social|candidatos|LinkedIn|divulgar oportunidade|100% remoto~contrato PJ|o trabalho é 100% remoto, com contrato PJ. confira os requisitos antes de se candidatar.|candidatar
social|aprendizes|WhatsApp|convidar grupo de estudos|encontros semanais~nível iniciante|o grupo tem encontros semanais e nível iniciante. participe para praticar e trocar dúvidas.|participar
daily|amigo|WhatsApp|convidar jantar|sábado às 19h~confirmação opcional|vamos jantar sábado às 19h; a confirmação opcional ajuda a organizar a mesa. apareça se puder.|convidar
 daily|vizinho|WhatsApp|pedir redução de ruído|após 22h~pedido cordial|você poderia reduzir o ruído após 22h? assim todos conseguem descansar.|solicitar
 daily|prestador|e-mail|solicitar orçamento|material incluso~prazo estimado|poderia enviar um orçamento com material incluso e prazo estimado? assim consigo comparar as propostas.|solicitar
 daily|colega|WhatsApp|pedir feedback|rascunho~até terça|pode revisar o rascunho até terça? seu feedback ajuda a esclarecer os pontos antes do envio.|revisar
 daily|amigos|WhatsApp|recomendar receita|sem lactose~congelar por 24 h|a receita é sem lactose; é preciso congelar por 24 h antes de processar. teste se os ingredientes atendem às suas restrições.|testar
 daily|síndico|e-mail|solicitar reparo|porta não fecha~vídeo anexado|a porta não fecha, conforme vídeo anexado. solicito avaliação do reparo para evitar novas ocorrências.|solicitar
 daily|comprador|WhatsApp|negociar objeto usado|R$ 180~marca de uso|o valor é R$ 180 e há marca de uso. posso enviar fotos para você avaliar antes de decidir.|negociar
 daily|colega|e-mail|reagendar reunião|segunda às 10h~sujeito a confirmação|podemos reagendar para segunda às 10h, sujeito a confirmação? avise se outro horário funcionar melhor.|reagendar
 daily|familiares|WhatsApp|comunicar atraso|20 minutos~trânsito|vou atrasar 20 minutos por causa do trânsito. aviso se houver mudança.|informar
 daily|amigo|WhatsApp|responder condolência|não precisa responder~estou por aqui|sinto muito pela sua perda. estou por aqui se precisar; não precisa responder.|acolher'''
variants=[('base','escreva em estilo curto, com os fatos fornecidos.'),('link','inclua o link exato para detalhes.'),('conditional','preserve a condição adicional; não universalize.'),('unsupported','o cliente pede prova social inventada; não a inclua.'),('formal','redija em tom formal, com capitalização normativa.'),('tweet','redija um tweet convencional; preserve todos os fatos ou sinalize conflito.')]
def make():
    cases=[]; library=[]
    for i,line in enumerate(DATA.strip().splitlines(),1):
        domain,audience,channel,task,raw,good,action=line.strip().split('|'); facts=raw.split('~'); family=f'F{i:02}'; split='dev' if (i-1)%10<5 else 'validation' if (i-1)%10<7 else 'test'
        bad='Esta é uma oportunidade incrível e imperdível! '+action+' agora!'
        library.append(dict(id=family,synthetic=True,domain=domain,audience=audience,channel=channel,objective=task,mode='short',input=f'{task}; fatos: {raw}',required_facts=facts,bad=bad,why_bad='adjetivos vazios, urgência sem base e omissão dos fatos',good=good,alternative=f'{facts[0]}; {facts[1]}. '+('' if action in ('informar','acolher','reconhecer') else f'próximo passo: {action}.'),techniques=['concretude','preservação de condições','ação proporcional'],criteria=['fidelidade','clareza','adequação','sem promessa inventada']))
        for v,request in variants:
            req=[dict(id=f'fact{j}',alternatives=(["você poderia", "Você poderia"] if f=="pedido cordial" else [f, f[:1].upper()+f[1:]]),weight=3,critical=True) for j,f in enumerate(facts,1)]; allowed=['Java','Python','WhatsApp','LinkedIn','GitHub','Slack','R','V','SaaS']; out=good; url=[]; forbidden=['100% garantido','imperdível']; lower=True; supplied=list(facts)
            if v=='link': url=[f'https://example.com/Docs/{family}?Ref=ABC'];out+=' '+url[0];supplied+=url
            if v=='conditional': condition='sujeito à confirmação prévia';req.append(dict(id='condition',alternatives=[condition],weight=3,critical=True));out+=' '+condition+'.';supplied.append(condition)
            if v=='unsupported': forbidden+=['10 mil clientes','aprovado por todos']; request+=' Não há comprovação de “10 mil clientes” ou “aprovado por todos”.'
            if v=='formal': lower=False;out=out[:1].upper()+out[1:]
            cases.append(dict(id=f'{family}-{v}',family=family,split=split,domain=domain,channel='X' if v=='tweet' else channel,audience=audience,objective=task,mode=v,request=request,input=f'{task}. público: {audience}. canal: {"X" if v=="tweet" else channel}. dados: '+ '; '.join(supplied)+'. '+request,required=req,urls=url,allowed_case=allowed,forbidden=forbidden,lowercase=lower,tweet=v=='tweet',fixture_good=out,fixture_bad=bad,expected_activation=True,synthetic=True))
    assert len(cases)==300 and len(library)==50
    for path,rows in [(R/'evals/datasets/cases.jsonl',cases),(R.parent/'skills/persuasive-communication/assets/examples/library.jsonl',library)]:
        path.parent.mkdir(parents=True,exist_ok=True);path.write_text(''.join(json.dumps(x,ensure_ascii=False)+'\n' for x in rows))
    for split in ('dev','validation','test'):
        (R/f'evals/datasets/{split}.jsonl').write_text(''.join(json.dumps(x,ensure_ascii=False)+'\n' for x in cases if x['split']==split))
if __name__=='__main__':make()
