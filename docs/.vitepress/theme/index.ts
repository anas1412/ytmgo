import { h } from 'vue'
import DefaultTheme from 'vitepress/theme'
import { type Theme } from 'vitepress'
import './custom.css'
import Landing from './Landing.vue'
import { REPO, cachedVersion, fetchVersion } from './release'

function showVersion(version: string) {
  document
    .querySelectorAll<HTMLAnchorElement>(
      `:is(.VPNavBar, .VPNavScreen) a[href^="https://github.com/${REPO}/releases"]`,
    )
    .forEach((a) => {
      const label = a.querySelector('span') ?? a
      if (label.textContent !== version) label.textContent = version
    })
}

function mountReleaseVersion() {
  if (typeof document === 'undefined') return

  let version: string | null = null

  const watch = () => {
    if (!document.body) {
      setTimeout(watch, 50)
      return
    }
    let queued = false
    new MutationObserver(() => {
      if (!version || queued) return
      queued = true
      setTimeout(() => {
        queued = false
        if (version) showVersion(version)
      }, 0)
    }).observe(document.body, { childList: true, subtree: true })

    if (version) showVersion(version)
  }

  const got = (v: string | null) => {
    if (!v) return
    version = v
    showVersion(v)
  }

  const hit = cachedVersion()
  if (hit) got(hit)
  fetchVersion().then(got).catch(() => {})

  watch()
}

export default {
  extends: DefaultTheme,
  Layout: () => h(DefaultTheme.Layout, null, { 'home-hero-before': () => h(Landing) }),
  enhanceApp() {
    mountReleaseVersion()
  },
} satisfies Theme
