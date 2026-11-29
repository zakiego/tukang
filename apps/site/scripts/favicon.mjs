// Writes app/favicon.ico (a 32px and a 16px PNG inside an ICO container)
// from the same mark as app/icon.svg. Rerun after changing the mark.
import { writeFileSync } from "node:fs"
import { createElement as h } from "react"
import { ImageResponse } from "next/og.js"

// The worker from app/icon.svg. Fills only, with the plate's border drawn as a
// second rect, because ImageResponse has no SVG strokes.
const GLYPH = "M9.99 17.2H22.01A6.4 6.4 0 1 1 9.99 17.2ZM9 13.4A7 7 0 0 1 13.7 6.79V13.4ZM14.9 13.4V6.49A7 7 0 0 1 17.1 6.49V13.4ZM18.3 13.4V6.79A7 7 0 0 1 23 13.4ZM7 12.6H25A1.4 1.4 0 0 1 25 15.4H7A1.4 1.4 0 0 1 7 12.6Z"

async function png(size) {
  const mark = h(
    "div",
    { style: { display: "flex", width: size, height: size } },
    h(
      "svg",
      { width: size, height: size, viewBox: "0 0 32 32" },
      h("rect", { width: 32, height: 32, rx: 8, fill: "#2a2c31" }),
      h("rect", { x: 1, y: 1, width: 30, height: 30, rx: 7, fill: "#161718" }),
      h("path", { d: GLYPH, fill: "#e8b04a" }),
    ),
  )
  const res = new ImageResponse(mark, { width: size, height: size })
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
