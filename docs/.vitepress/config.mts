import { defineConfig } from 'vitepress'

export default defineConfig({
  title: 'owo',
  description: 'File-based portfolio web server',
  base: '/owo/',
  srcExclude: ['styling-guide.md'],
  themeConfig: {
    nav: [
      { text: 'Guide', link: '/guide/getting-started' },
      { text: 'API', link: '/api/' },
    ],
    sidebar: {
      '/guide/': [
        {
          text: 'Guide',
          items: [
            { text: 'Getting started', link: '/guide/getting-started' },
            { text: 'Configuration', link: '/guide/configuration' },
            { text: 'Content and .meta', link: '/guide/content' },
            { text: 'Deployment', link: '/guide/deployment' },
            { text: 'Infrastructure', link: '/guide/infrastructure' },
            { text: 'Styling and customization', link: '/guide/styling' },
          ],
        },
      ],
    },
    search: {
      provider: 'local',
    },
    socialLinks: [
      { icon: 'github', link: 'https://github.com/iwwwanow/owo' },
    ],
  },
})
