import { For, Show, createSignal, onMount } from 'solid-js'
import { Layout } from '../components/Layout'
import { GitHubMark, Icon } from '../components/Icon'
import { release, repo } from '../site'
import { Tr, useT } from '../i18n'

type OS = 'mac' | 'windows' | 'linux'

// A download of a platform: the asset of the latest release it is, found by
// its name, as `mygo build` names installers.
type Build = { label: [string, string]; kind: [string, string]; match: (name: string) => boolean; primary?: boolean }

const has = (...parts: string[]) => (name: string) => {
  const n = name.toLowerCase()
  return parts.every((p) => n.includes(p))
}

const platforms: { os: OS; name: string; note: [string, string]; builds: Build[] }[] = [
  {
    os: 'mac',
    name: 'macOS',
    note: ['macOS 13 or later, for Apple Silicon and Intel', 'macOS 13 或更新，支持 Apple 芯片与 Intel 处理器'],
    builds: [
      { label: ['Apple Silicon', 'Apple 芯片'], kind: ['.dmg', '.dmg'], match: has('arm64', '.dmg'), primary: true },
      { label: ['Intel', 'Intel'], kind: ['.dmg', '.dmg'], match: has('amd64', '.dmg') },
    ],
  },
  {
    os: 'windows',
    name: 'Windows',
    note: ['Windows x64 and ARM64', '支持 Windows x64 与 ARM64'],
    builds: [
      { label: ['x64', 'x64'], kind: ['Installer', '安装程序'], match: has('setup', 'amd64', '.exe'), primary: true },
      { label: ['ARM64', 'ARM64'], kind: ['Installer', '安装程序'], match: has('setup', 'arm64', '.exe') },
    ],
  },
  {
    os: 'linux',
    name: 'Linux',
    note: [
      '.deb for Debian and Ubuntu, archives for other distributions',
      'Debian 与 Ubuntu 用 .deb，其他发行版用压缩包',
    ],
    builds: [
      { label: ['x64', 'x64'], kind: ['.deb', '.deb'], match: has('amd64', '.deb'), primary: true },
      { label: ['ARM64', 'ARM64'], kind: ['.deb', '.deb'], match: has('arm64', '.deb') },
      { label: ['x64', 'x64'], kind: ['.tar.gz', '.tar.gz'], match: has('linux', 'amd64', '.tar.gz') },
      { label: ['ARM64', 'ARM64'], kind: ['.tar.gz', '.tar.gz'], match: has('linux', 'arm64', '.tar.gz') },
    ],
  },
]

const assets = release?.assets ?? []
const availablePlatforms = platforms.filter((p) => p.builds.some((b) => assets.some((a) => b.match(a.name))))

function detectOS(): OS | undefined {
  const ua = navigator.userAgent
  if (/iPhone|iPad|Android/.test(ua)) return undefined
  if (/Mac/.test(ua)) return 'mac'
  if (/Windows/.test(ua)) return 'windows'
  if (/Linux|X11/.test(ua)) return 'linux'
}

function megabytes(bytes: number) {
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

function day(iso: string, lang: 'en' | 'zh') {
  const d = new Date(iso)
  if (lang === 'zh') return `${d.getFullYear()}年${d.getMonth() + 1}月${d.getDate()}日`
  return d.toLocaleDateString('en-US', { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' })
}

export function Download() {
  const t = useT()
  // The page is rendered at build time; the system of the visitor comes
  // once it runs in the browser.
  const [os, setOS] = createSignal<OS>()
  onMount(() => setOS(detectOS()))

  return (
    <Layout>
      <section class="download">
        <div class="section-head download-head">
          <p class="eyebrow">{t('Download', '下载')}</p>
          <h1 class="display">
            <Tr
              en={
                <>
                  <span>Put your music</span> <span>on the desktop.</span>
                </>
              }
              zh={
                <>
                  <span>把音乐，</span>
                  <span>装进桌面。</span>
                </>
              }
            />
          </h1>
          <p class="fine download-version">
            <Show
              when={release}
              fallback={t('No release has been published yet. Build Versebay from source.', 'Versebay 暂未发布版本，可从源码构建。')}
            >
              {(r) => t(
                `Version ${r().tag_name.replace(/^v/, '')} · Released ${day(r().published_at, 'en')}`,
                `版本 ${r().tag_name.replace(/^v/, '')} · 发布于 ${day(r().published_at, 'zh')}`,
              )}
            </Show>
          </p>
        </div>

        <Show when={availablePlatforms.length > 0}>
          <div class="platforms">
            <For each={availablePlatforms}>
              {(p) => (
                <article class="platform">
                  <div class="platform-head">
                    <h2>{p.name}</h2>
                    <Show when={os() === p.os}>
                      <span class="pill">{t('Your system', '你的系统')}</span>
                    </Show>
                  </div>
                  <p class="platform-note">{t(...p.note)}</p>
                  <div class="platform-builds">
                    <For each={p.builds}>
                      {(b) => (
                        <Show when={assets.find((a) => b.match(a.name))}>
                          {(a) => (
                            <a class="build" classList={{ primary: b.primary }} href={a().browser_download_url}>
                              <Icon name="download" size={16} />
                              <span class="build-label">{t(...b.label)}</span>
                              <span class="build-kind">{t(...b.kind)}</span>
                              <span class="build-size">{megabytes(a().size)}</span>
                            </a>
                          )}
                        </Show>
                      )}
                    </For>
                  </div>
                </article>
              )}
            </For>
          </div>
        </Show>

        <div class="install">
          <h2>{t('Build from source', '从源码构建')}</h2>
          <p>
            {t(
              'Follow the repository instructions to build Versebay. Install new versions manually.',
              '按照仓库中的说明构建 Versebay，新版本需手动安装。',
            )}
          </p>
          <a class="btn btn-primary" href={`${repo}#build`}>
            <GitHubMark size={16} />
            {t('Build from source', '从源码构建')}
          </a>
        </div>

        <Show when={release}>
          <p class="fine download-more">
            <GitHubMark size={14} />
            <a href={`${repo}/releases`}>{t('All releases and what changed', '所有版本与更新说明')}</a>
          </p>
        </Show>
      </section>
    </Layout>
  )
}
