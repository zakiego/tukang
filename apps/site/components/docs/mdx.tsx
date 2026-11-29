import { Step, Steps } from "fumadocs-ui/components/steps"
import defaultMdxComponents from "fumadocs-ui/mdx"
import type { MDXComponents } from "mdx/types"
import { JobLifeDiagram, SetupDiagram } from "@/components/docs/diagrams"

export function getMDXComponents(components?: MDXComponents) {
  return { ...defaultMdxComponents, JobLifeDiagram, SetupDiagram, Step, Steps, ...components } satisfies MDXComponents
}

export const useMDXComponents = getMDXComponents

declare global {
  type MDXProvidedComponents = ReturnType<typeof getMDXComponents>
}
