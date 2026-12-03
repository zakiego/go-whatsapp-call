import { Step, Steps } from "fumadocs-ui/components/steps"
import defaultMdxComponents from "fumadocs-ui/mdx"
import type { MDXComponents } from "mdx/types"

import { CallDiagram } from "@/components/diagram/docs-diagrams"

export function getMDXComponents(components?: MDXComponents) {
  return { ...defaultMdxComponents, Step, Steps, CallDiagram, ...components } satisfies MDXComponents
}

export const useMDXComponents = getMDXComponents

declare global {
  type MDXProvidedComponents = ReturnType<typeof getMDXComponents>
}
