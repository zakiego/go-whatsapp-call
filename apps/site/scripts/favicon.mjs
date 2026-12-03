// Writes app/favicon.ico (a 32px and a 16px PNG inside an ICO container)
// from the same mark as app/icon.svg. Rerun after changing the mark.
import { writeFileSync } from "node:fs"
import { createElement as h } from "react"
import { ImageResponse } from "next/og.js"

// The handset paths from components/mark.tsx (lucide's phone-call, ISC).
const PATHS = [
  "M13 2a9 9 0 0 1 9 9",
  "M13 6a5 5 0 0 1 5 5",
  "M13.832 16.568a1 1 0 0 0 1.213-.303l.355-.465A2 2 0 0 1 17 15h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2A18 18 0 0 1 2 4a2 2 0 0 1 2-2h3a2 2 0 0 1 2 2v3a2 2 0 0 1-.8 1.6l-.468.351a1 1 0 0 0-.292 1.233 14 14 0 0 0 6.392 6.384",
]

async function png(size) {
  const mark = h(
    "svg",
    { width: size, height: size, viewBox: "0 0 32 32" },
    h("rect", { x: 1, y: 1, width: 30, height: 30, rx: 7, fill: "#f7f8f8" }),
    h(
      "g",
      { transform: "translate(7 7) scale(0.75)", fill: "none", stroke: "#08090a", strokeWidth: 2.4, strokeLinecap: "round", strokeLinejoin: "round" },
      ...PATHS.map((d) => h("path", { key: d, d })),
    ),
  )
  const res = new ImageResponse(h("div", { style: { display: "flex", width: size, height: size } }, mark), { width: size, height: size })
  return Buffer.from(await res.arrayBuffer())
}

const images = [await png(32), await png(16)]
const header = Buffer.alloc(6)
header.writeUInt16LE(0, 0)
header.writeUInt16LE(1, 2)
header.writeUInt16LE(images.length, 4)
let offset = 6 + 16 * images.length
const entries = images.map((img, i) => {
  const size = i === 0 ? 32 : 16
  const e = Buffer.alloc(16)
  e.writeUInt8(size, 0)
  e.writeUInt8(size, 1)
  e.writeUInt16LE(1, 4)
  e.writeUInt16LE(32, 6)
  e.writeUInt32LE(img.length, 8)
  e.writeUInt32LE(offset, 12)
  offset += img.length
  return e
})
writeFileSync(new URL("../app/favicon.ico", import.meta.url), Buffer.concat([header, ...entries, ...images]))
