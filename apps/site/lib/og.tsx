import { readFile } from "node:fs/promises"
import { join } from "node:path"
import { ImageResponse } from "next/og"
import { MARK_PATHS } from "@/components/mark"
import { site } from "./site"

// Social cards, 1200 x 630 (docs/style/ui.md, Social card). Satori reads WOFF
// but not WOFF2, and @fontsource/inter 6 ships only WOFF2, so the 5.3.2 WOFF
// cuts live in lib/og-fonts (OFL, see OFL.txt there), read relative to the site
// (the build runs in apps/site). Satori can't read CSS variables, so the token
// values are copied here.
const INK = "#08090a"
const PAPER = "#f7f8f8"
const DIM = "#8a8f98"
const RULE = "#23252a"

export const ogSize = { width: 1200, height: 630 }

const font = (file: string) => readFile(join(process.cwd(), "lib/og-fonts", file))

function MarkSvg({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32">
      <rect x="1" y="1" width="30" height="30" rx="7" fill={PAPER} />
      <g transform="translate(7 7) scale(0.75)" fill="none" stroke={INK} strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round">
        {MARK_PATHS.map((d) => (
          <path key={d} d={d} />
        ))}
      </g>
    </svg>
  )
}

export function markImage(size: number) {
  return new ImageResponse(
    (
      <div style={{ display: "flex", width: "100%", height: "100%", alignItems: "center", justifyContent: "center", background: INK }}>
        <MarkSvg size={Math.round(size * 0.72)} />
      </div>
    ),
    { width: size, height: size },
  )
}

// section: "by Zakiego" on the home card, the docs section name on a docs page.
export async function ogImage({ title, line, section }: { title: string; line: string; section?: string }) {
  const [regular, medium, semibold] = await Promise.all([
    font("inter-latin-400-normal.woff"),
    font("inter-latin-500-normal.woff"),
    font("inter-latin-600-normal.woff"),
  ])
  return new ImageResponse(
    (
      <div
        style={{
          display: "flex",
          flexDirection: "column",
          width: "100%",
          height: "100%",
          padding: 72,
          background: INK,
          color: PAPER,
          fontFamily: "Inter",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 18 }}>
          <MarkSvg size={52} />
          <div style={{ display: "flex", fontSize: 36, fontWeight: 600, letterSpacing: "-0.02em" }}>{site.name}</div>
          <div style={{ display: "flex", fontSize: 36, letterSpacing: "-0.02em", color: DIM }}>{section ?? "by Zakiego"}</div>
        </div>
        <div style={{ display: "flex", flexDirection: "column", gap: 24, marginTop: "auto" }}>
          <div
            style={{
              display: "flex",
              fontSize: title.length > 40 ? 64 : 76,
              fontWeight: 500,
              letterSpacing: "-0.022em",
              lineHeight: 1.05,
              maxWidth: 1000,
            }}
          >
            {title}
          </div>
          <div style={{ display: "flex", fontSize: 32, color: DIM, lineHeight: 1.35, maxWidth: 980 }}>{line}</div>
        </div>
        <div style={{ display: "flex", marginTop: 48, paddingTop: 28, borderTop: `2px solid ${RULE}`, fontSize: 30, color: DIM }}>
          {new URL(site.url).host}
        </div>
      </div>
    ),
    {
      ...ogSize,
      fonts: [
        { name: "Inter", data: regular, weight: 400, style: "normal" },
        { name: "Inter", data: medium, weight: 500, style: "normal" },
        { name: "Inter", data: semibold, weight: 600, style: "normal" },
      ],
    },
  )
}
