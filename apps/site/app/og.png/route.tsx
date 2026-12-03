import { ogImage } from "@/lib/og"
import { site } from "@/lib/site"

export const revalidate = false

export function GET() {
  return ogImage({ title: site.headline, line: "A pure Go library that rings, plays your clip once they answer and hangs up" })
}
