import { defineConfig } from 'vitepress'

export default defineConfig({
  lang: 'pt-BR',
  title: 'Dex CLI',
  description: 'Uma CLI para tarefas recorrentes de engenharia de software, com comandos reutilizáveis e contexto configurável.',
  cleanUrls: true,
  base: process.env.DEX_DOCS_BASE || '/',
  head: [['meta', { name: 'theme-color', content: '#0c7558' }]],
  vite: {
    resolve: {
      // VitePress 1.6.4 usa a URL do índice na atualização da busca.
      // O Vite 6 resolve HMR por ID; normalizamos apenas esse módulo virtual.
      alias: [{ find: /^\/@localSearchIndex$/, replacement: '@localSearchIndex' }],
    },
  },
  themeConfig: {
    siteTitle: 'Dex CLI',
    logo: '/dex-mark.svg',
    nav: [
      { text: 'Começar', link: '/guide/introduction' },
      { text: 'Guias', link: '/guide/' },
      { text: 'Referência CLI', link: '/reference/' },
    ],
    sidebar: {
      '/guide/': [
        {
          text: 'Comece por aqui',
          items: [
            { text: 'Introdução', link: '/guide/introduction' },
            { text: 'Instalação', link: '/guide/installation' },
            { text: 'Primeiro uso', link: '/guide/getting-started' },
          ],
        },
        {
          text: 'Conheça o Dex',
          items: [
            { text: 'Como funciona', link: '/guide/how-it-works' },
            { text: 'Ciclo de engenharia', link: '/guide/workflows' },
          ],
        },
        {
          text: 'Guias práticos',
          items: [
            { text: 'Todos os guias', link: '/guide/' },
            { text: 'Inventário', link: '/guide/organizations' },
            { text: 'Ambientes', link: '/guide/environments' },
            { text: 'Credenciais', link: '/guide/credentials' },
          ],
        },
        {
          text: 'Logs',
          collapsed: true,
          items: [
            { text: 'Trabalhar com logs', link: '/guide/logs-contract' },
            { text: 'Listar arquivos', link: '/guide/logs-list' },
            { text: 'Coletar logs', link: '/guide/logs-get' },
            { text: 'Pesquisar conteúdo', link: '/guide/logs-search' },
          ],
        },
        {
          text: 'Host',
          items: [
            { text: 'Inspecionar máquina local', link: '/guide/host-inspect' },
          ],
        },
        {
          text: 'Boas práticas',
          items: [
            { text: 'Segurança', link: '/guide/security' },
          ],
        },
      ],
      '/reference/': [
        {
          text: 'Referência CLI',
          items: [
            { text: 'Visão geral', link: '/reference/' },
            { text: 'dex --help', link: '/reference/dex' },
          ],
        },
        {
          text: 'config',
          collapsed: true,
          items: [
            { text: 'Visão geral e ajuda', link: '/reference/dex_config' },
            { text: 'init', link: '/reference/dex_config_init' },
            { text: 'path', link: '/reference/dex_config_path' },
            { text: 'validate', link: '/reference/dex_config_validate' },
          ],
        },
        {
          text: 'env',
          collapsed: true,
          items: [
            { text: 'Visão geral e ajuda', link: '/reference/dex_env' },
            { text: 'list', link: '/reference/dex_env_list' },
            { text: 'show', link: '/reference/dex_env_show' },
            { text: 'use', link: '/reference/dex_env_use' },
          ],
        },
        {
          text: 'credentials',
          collapsed: true,
          items: [
            { text: 'Visão geral e ajuda', link: '/reference/dex_credentials' },
            { text: 'set', link: '/reference/dex_credentials_set' },
            { text: 'status', link: '/reference/dex_credentials_status' },
            { text: 'remove', link: '/reference/dex_credentials_remove' },
          ],
        },
        {
          text: 'logs',
          collapsed: true,
          items: [
            { text: 'Visão geral e ajuda', link: '/reference/dex_logs' },
            { text: 'list', link: '/reference/dex_logs_list' },
            { text: 'get', link: '/reference/dex_logs_get' },
            { text: 'search', link: '/reference/dex_logs_search' },
          ],
        },
        {
          text: 'host',
          collapsed: true,
          items: [
            { text: 'Visão geral e ajuda', link: '/reference/dex_host' },
            { text: 'inspect', link: '/reference/dex_host_inspect' },
          ],
        },
        {
          text: 'Utilitários',
          collapsed: true,
          items: [
            { text: 'completion', link: '/reference/dex_completion' },
            { text: 'Bash', link: '/reference/dex_completion_bash' },
            { text: 'Fish', link: '/reference/dex_completion_fish' },
            { text: 'PowerShell', link: '/reference/dex_completion_powershell' },
            { text: 'Zsh', link: '/reference/dex_completion_zsh' },
            { text: 'docs', link: '/reference/dex_docs' },
            { text: 'docs generate', link: '/reference/dex_docs_generate' },
          ],
        },
      ],
    },
    outline: { level: [2, 3], label: 'Nesta página' },
    docFooter: { prev: 'Anterior', next: 'Próximo' },
    returnToTopLabel: 'Voltar ao topo',
    sidebarMenuLabel: 'Menu',
    darkModeSwitchLabel: 'Aparência',
    lightModeSwitchTitle: 'Usar tema claro',
    darkModeSwitchTitle: 'Usar tema escuro',
    search: {
      provider: 'local',
      options: {
        locales: {
          root: {
            translations: {
              button: {
                buttonText: 'Buscar',
                buttonAriaLabel: 'Buscar na documentação',
              },
              modal: {
                displayDetails: 'Ver detalhes',
                resetButtonTitle: 'Limpar busca',
                backButtonTitle: 'Fechar busca',
                noResultsText: 'Nenhum resultado encontrado',
                footer: {
                  selectText: 'Selecionar',
                  selectKeyAriaLabel: 'Enter',
                  navigateText: 'Navegar',
                  navigateUpKeyAriaLabel: 'Seta para cima',
                  navigateDownKeyAriaLabel: 'Seta para baixo',
                  closeText: 'Fechar',
                  closeKeyAriaLabel: 'Esc',
                },
              },
            },
          },
        },
      },
    },
  },
})
