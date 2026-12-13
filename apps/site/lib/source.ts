import { llms, loader } from "fumadocs-core/source"
import { metaSchema, pageSchema } from "fumadocs-core/source/schema"
import { defineDocs } from "fumadocs-mdx/macro"
import { docsRoute } from "./site"

const docs = defineDocs({
  dir: "content/docs",
  // fumadocs-mdx 16 loads pages lazily by default. The site is a static
  // export, so load every page up front and keep page.data.body and toc.
  docs: { async: false, schema: pageSchema, postprocess: { includeProcessedMarkdown: true } },
  meta: { schema: metaSchema },
})

export const source = loader({
  baseUrl: docsRoute,
  source: docs.toFumadocsSource(),
})

// /llms.txt and the per-page Markdown at /llms.mdx/docs/<slug>/content.md.
export const docsLlms = llms(source, {
  renderPage: async (page) => `# ${page.data.title} (${page.url})\n\n${await page.data.getText("processed")}`,
})

// Not /api/search: a static export has no API routes, so the index ships as a file.
export const searchIndexRoute = "/search.json"
