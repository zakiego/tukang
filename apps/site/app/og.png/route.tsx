import { ogImage } from "@/lib/og"
import { site } from "@/lib/site"

// Exported as out/og.png, so the host serves it with an image/png content type.
export const dynamic = "force-static"

export function GET() {
  return ogImage({ kicker: "by Zakiego", title: site.headline, description: site.description, ornament: true })
}
