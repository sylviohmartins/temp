<script setup lang="ts">
import { withBase } from 'vitepress'

const commands = [
  {
    label: 'COMANDOS PRINCIPAIS',
    items: [
      { name: 'dex env', description: 'Seleciona ambientes e contextos' },
      { name: 'dex logs', description: 'Consultar, coletar e analisar logs de aplicações' },
    ],
  },
  {
    label: 'CONFIGURAÇÃO',
    items: [
      { name: 'dex config', description: 'Gerencia a configuração local' },
      { name: 'dex credentials', description: 'Guarda e verifica credenciais no cofre do Linux' },
    ],
  },
]

const stages = [
  {
    number: '01',
    title: 'Preparar',
    description: 'Ambientes, ferramentas, serviços e configurações.',
  },
  {
    number: '02',
    title: 'Desenvolver',
    description: 'Qualidade, revisão e entendimento de código.',
  },
  {
    number: '03',
    title: 'Entregar',
    description: 'Repositórios, pipelines, releases e deploy.',
  },
  {
    number: '04',
    title: 'Operar',
    description: 'Disponibilidade, infraestrutura e diagnóstico.',
  },
]
</script>

<template>
  <div class="dex-home">
    <section class="dex-hero" aria-labelledby="dex-hero-title">
      <div class="dex-hero-copy">
        <p class="dex-eyebrow"><span class="dex-dot" aria-hidden="true"></span> DEX CLI <span class="dex-eyebrow-separator">/</span> DEVELOPER EXPERIENCE</p>
        <h1 id="dex-hero-title">Seu trabalho.<br><span>Um terminal.</span></h1>
        <p class="dex-hero-lead">
          Comandos para tarefas recorrentes de engenharia de software, do preparo do ambiente
          à operação. A mesma forma de trabalhar, adaptada a cada projeto.
        </p>
        <div class="dex-actions">
          <a class="dex-action dex-action-primary" :href="withBase('/guide/installation')">
            Instalar o Dex <span aria-hidden="true">→</span>
          </a>
          <a class="dex-action dex-action-secondary" :href="withBase('/reference/')">
            Referência CLI
          </a>
        </div>
        <p class="dex-hero-note">
          O Dex está em desenvolvimento.
          <a :href="withBase('/guide/introduction')">Conheça a proposta.</a>
        </p>
      </div>

      <div class="dex-hero-preview">
        <div class="dex-terminal" role="group" aria-label="Trecho da ajuda de comandos disponíveis no Dex">
          <div class="dex-terminal-header">
            <span class="dex-terminal-led" aria-hidden="true"></span>
            <span>dex / terminal</span>
            <span class="dex-terminal-header-aside">TRECHO DA AJUDA</span>
          </div>
          <div class="dex-terminal-content">
            <p class="dex-terminal-prompt"><span aria-hidden="true">$</span> dex --help</p>
            <p class="dex-terminal-brand">Dex CLI <span>• Developer Experience</span></p>
            <div v-for="group in commands" :key="group.label" class="dex-terminal-group">
              <p class="dex-terminal-group-title">{{ group.label }}</p>
              <div v-for="command in group.items" :key="command.name" class="dex-terminal-command">
                <code>{{ command.name }}</code>
                <span>{{ command.description }}</span>
              </div>
            </div>
          </div>
        </div>
        <a class="dex-preview-link" :href="withBase('/reference/dex')">
          Ver ajuda completa <span aria-hidden="true">↗</span>
        </a>
      </div>
    </section>

    <section class="dex-section dex-scope" aria-labelledby="dex-scope-title">
      <div class="dex-section-intro">
        <div>
          <p class="dex-kicker">UM LUGAR PARA SUAS FERRAMENTAS</p>
          <h2 id="dex-scope-title">Da configuração à operação.</h2>
        </div>
        <p>
          O Dex foi pensado para acompanhar o ciclo de desenvolvimento, independentemente
          da stack ou do ambiente.
        </p>
      </div>
      <ol class="dex-stage-list">
        <li v-for="stage in stages" :key="stage.number" class="dex-stage">
          <span class="dex-stage-number" aria-hidden="true">{{ stage.number }}</span>
          <div>
            <h3>{{ stage.title }}</h3>
            <p>{{ stage.description }}</p>
          </div>
        </li>
      </ol>
      <p class="dex-scope-note">
        Esta é a visão do produto. Os recursos são disponibilizados gradualmente.
        <a :href="withBase('/guide/workflows')">Conheça o ciclo de engenharia <span aria-hidden="true">→</span></a>
      </p>
    </section>

    <section class="dex-section dex-concept" aria-labelledby="dex-concept-title">
      <div class="dex-concept-copy">
        <p class="dex-kicker">A MESMA TAREFA, OUTROS CONTEXTOS</p>
        <h2 id="dex-concept-title">Uma tarefa. <span>Diferentes contextos.</span></h2>
        <p>
          O comando descreve a operação. Projeto, ambiente e permissões fornecem
          o contexto. A proposta é adaptar a execução sem criar um novo comando para cada cenário.
        </p>
        <a class="dex-text-link" :href="withBase('/guide/how-it-works')">Entenda como funciona <span aria-hidden="true">→</span></a>
      </div>
      <div class="dex-example" aria-label="Exemplo de comando existente com contexto configurado">
        <p class="dex-example-label">UM EXEMPLO ATUAL</p>
        <code>dex logs list --project app --env staging --dry-run</code>
        <p>
          O comando é o mesmo; projeto e ambiente vêm do inventário.
          Nesta operação, <code>--dry-run</code> exibe apenas uma prévia local.
        </p>
      </div>
    </section>

    <section class="dex-section dex-start" aria-labelledby="dex-start-title">
      <div class="dex-start-copy">
        <p class="dex-kicker">DOCUMENTAÇÃO</p>
        <h2 id="dex-start-title">Comece por aqui.</h2>
        <p>Encontre o caminho mais curto para conhecer e usar os recursos disponíveis.</p>
      </div>
      <nav class="dex-start-nav" aria-label="Acessos rápidos à documentação">
        <a :href="withBase('/guide/installation')">Instalação <span aria-hidden="true">↗</span></a>
        <a :href="withBase('/guide/')">Guias <span aria-hidden="true">↗</span></a>
        <a :href="withBase('/reference/')">Referência CLI <span aria-hidden="true">↗</span></a>
      </nav>
    </section>
  </div>
</template>
