import type { Lang } from './i18n'
import type { Plugin } from './plugins'

export const repo = 'https://github.com/chinnsenn/mygo-music'
export const upstream = 'https://github.com/egoist/mygo-music'

export type Asset = { name: string; size: number; browser_download_url: string }
export type Release = { tag_name: string; published_at: string; assets: Asset[] }

declare const __RELEASE__: Release | null
// The latest release at build time, or null if none has been published.
export const release = __RELEASE__

declare const __PLUGINS__: Plugin[]
// The plugins on GitHub, as they were when the site was built.
export const builtPlugins = __PLUGINS__
export const mygo = 'https://mygo.egoist.dev'

export const site = {
  name: 'Versebay',
  title: {
    en: 'Versebay · Local music and synced lyrics',
    zh: 'Versebay · 本地音乐与歌词同步',
  } satisfies Record<Lang, string>,
  description: {
    en: 'Versebay plays local music with tags, covers and synced lyrics. Drag to adjust lyric timing, and add plugins for more music sources. Written in Go with MyGo, no WebView.',
    zh: 'Versebay 播放本地音乐，读取标签、封面与歌词。拖拽即可调整歌词时间，还能通过插件接入更多音乐来源。用 Go 与 MyGo 写成，原生界面，没有 WebView。',
  } satisfies Record<Lang, string>,
}
