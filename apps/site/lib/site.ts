import { createGetUrl } from "fumadocs-core/source"

export const site = {
  name: "Tukang",
  url: "https://tukang.zakiego.com",
  repo: "https://github.com/zakiego/tukang",
  headline: "Run GitHub Actions jobs on your own Docker host",
  title: "Tukang: run GitHub Actions jobs on your own Docker host",
  description:
    "Tukang starts a fresh runner container for each queued GitHub Actions job and removes it when the job ends, so nothing runs while CI is idle.",
  ink: "#08090a",
} as const

// Bump ?v= when the card changes, so link previews fetch it again.
export const siteImage = { url: "/og.png?v=1", width: 1200, height: 630, alt: site.title }

export const docsRoute = "/docs"
export const docsImageRoute = "/og/docs"
export const docsContentRoute = "/llms.mdx/docs"

const getImageUrl = createGetUrl(docsImageRoute)
const getContentUrl = createGetUrl(docsContentRoute)

// Each docs page's social card, exported as a static file next to the page.
export function getPageImageUrl(page: { slugs: string[]; locale?: string }) {
  const segments = [...page.slugs, "image.png"]
  return { segments, url: getImageUrl(segments, page.locale) }
}

// Each docs page as Markdown, for agents and the "Copy Markdown" button.
export function getPageMarkdownUrl(page: { slugs: string[]; locale?: string }) {
  const segments = [...page.slugs, "content.md"]
  return { segments, url: getContentUrl(segments, page.locale) }
}
