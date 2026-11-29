import { readFile } from "node:fs/promises"
import { join } from "node:path"
import { ImageResponse } from "next/og"

// Social cards, 1200 x 630, after docs/style/ui.md (Social card): the page
// color, 72px padding, Inter. Satori can't read CSS variables, so the values
// are copied from app/globals.css.
const INK = "#08090a"
const PAPER = "#f7f8f8"
const MUTED = "#8a8f98"
const RULE = "#23252a"
const AMBER = "#e8b04a"

export const ogSize = { width: 1200, height: 630 }

// Inter ships as static TTFs in assets/fonts, because ImageResponse can't read woff2.
async function font(file: string) {
  return readFile(join(process.cwd(), "assets/fonts", file))
}

// The worker from app/icon.svg. Fills only, with the plate's border drawn as a
// second rect, because ImageResponse has no SVG strokes.
const GLYPH = "M9.99 17.2H22.01A6.4 6.4 0 1 1 9.99 17.2ZM9 13.4A7 7 0 0 1 13.7 6.79V13.4ZM14.9 13.4V6.49A7 7 0 0 1 17.1 6.49V13.4ZM18.3 13.4V6.79A7 7 0 0 1 23 13.4ZM7 12.6H25A1.4 1.4 0 0 1 25 15.4H7A1.4 1.4 0 0 1 7 12.6Z"

function Mark({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32">
      <rect width="32" height="32" rx="8" fill="#2a2c31" />
      <rect x="1" y="1" width="30" height="30" rx="7" fill="#161718" />
      <path d={GLYPH} fill={AMBER} />
    </svg>
  )
}

export function markImage(size: number) {
  return new ImageResponse(
    (
      <div style={{ display: "flex", width: "100%", height: "100%", alignItems: "center", justifyContent: "center", background: INK }}>
        <Mark size={size * 0.72} />
      </div>
    ),
    { width: size, height: size },
  )
}

// The ornament from the hero: the states a job passes through.
const STATES = ["queued", "runner up", "gate open", "running", "removed"]

export async function ogImage({ kicker, title, description, ornament = false }: { kicker: string; title: string; description: string; ornament?: boolean }) {
  const [regular, medium, semibold] = await Promise.all([font("Inter-Regular.ttf"), font("Inter-Medium.ttf"), font("Inter-SemiBold.ttf")])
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
          backgroundImage: "radial-gradient(circle at 1px 1px, rgba(255,255,255,0.07) 1px, transparent 0)",
          backgroundSize: "24px 24px",
          color: PAPER,
          fontFamily: "Inter",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 18 }}>
          <Mark size={52} />
          <div style={{ display: "flex", fontSize: 36, fontWeight: 600, letterSpacing: "-0.02em" }}>Tukang</div>
          <div style={{ display: "flex", fontSize: 36, letterSpacing: "-0.02em", color: MUTED }}>{kicker}</div>
        </div>
        <div style={{ display: "flex", flexDirection: "column", gap: 24, marginTop: "auto" }}>
          <div style={{ display: "flex", fontSize: title.length > 40 ? 64 : 76, lineHeight: 1.05, fontWeight: 500, letterSpacing: "-0.022em", maxWidth: 1000 }}>
            {title}
          </div>
          {ornament ? (
            <div style={{ display: "flex", alignItems: "center", gap: 10, fontSize: 26, color: "#d0d6e0" }}>
              {STATES.map((s, i) => (
                <div key={s} style={{ display: "flex", alignItems: "center", gap: 10 }}>
                  <div
                    style={{
                      display: "flex",
                      border: `1px solid ${i === 3 ? AMBER : "#34343a"}`,
                      color: i === 3 ? AMBER : "#d0d6e0",
                      borderRadius: 999,
                      padding: "6px 18px",
                    }}
                  >
                    {s}
                  </div>
                  {i < STATES.length - 1 ? <div style={{ display: "flex", color: "#62666d" }}>→</div> : null}
                </div>
              ))}
            </div>
          ) : (
            <div style={{ display: "flex", fontSize: 32, color: MUTED, lineHeight: 1.35, maxWidth: 980 }}>{description}</div>
          )}
        </div>
        <div style={{ display: "flex", marginTop: 48, paddingTop: 28, borderTop: `2px solid ${RULE}`, fontSize: 30, color: MUTED }}>
          tukang.zakiego.com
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
