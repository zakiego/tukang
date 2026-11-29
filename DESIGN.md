# Tukang site design

Where the design rules live:

- `docs/style/ui.md`: the look this site shares with the maintainer's other projects (tokens, type, header, footer, buttons, the landing page's section order).
- `docs/site-contract.md`: what is specific to this product's landing page and docs.
- `PRODUCT.md`: who it's for and the facts the UI must not contradict.

This file records design calls about Tukang as they're made. A rule that would hold for any project doesn't belong here.

## Decisions

- 2026-11-29, mark and accent (agent's pick). The mark was a T stroked in amber `#e8b04a` on a dark plate (replaced on 2026-11-30, below), the same glyph the dashboard uses in its header and favicon, so the site and the product read as one thing. Amber is the accent everywhere: focus rings, the demo's moving dot, the "waiting for the gate" state.
- 2026-11-29, landing hero (agent's pick). The hero shows one job's life in a framed stage, from the left: the job queued on GitHub, the Docker host where `tukang serve` starts `tukang-job-web` and walks it through the supervisor's states, and the dashboard that records the result. It ends with "0 job containers", because the point of the product is that nothing runs while CI is idle. The state labels are the dashboard's own, so the demo can't drift from the product.
- 2026-11-29, landing frame. The header, footer, credit line and closing pills come from `docs/style/ui.md`, for parity with the maintainer's other sites. The headline, hero visual, mark and the three middle sections are Tukang's own.
- 2026-11-29, numbers on the landing. Only the three numbers measured with the shell script Tukang grew out of (on a Mac mini M4 with OrbStack) and the image size of the current build appear, each with where it was measured. No job durations, because none were measured with Tukang itself yet.
- 2026-11-29, social cards. One card for the home page (`/og.png`, with the hero's job states as its ornament) and one per docs page (`/og/docs/<slug>/image.png`, section name "Docs"), after recall's routes. The cards load Inter 400, 500 and 600 from `apps/site/assets/fonts`, so the title really renders at weight 500.
- 2026-11-29, docs diagrams. Drawn with `components/docs/diagrams.tsx` (an icon on each box, one column so nothing scrolls sideways at 390px), not ASCII. GitHub boxes use GitHub's real mark.
- 2026-11-30, mark (maintainer's pick). The mark is now a worker: an amber hard hat with a ridge, over a face, on the same dark plate. Tukang is Indonesian for a tradesman, so the mark shows the one doing the work. It's one color, and the gaps between the hat and the face carry the shape. The glyph is one filled path with no strokes, so the SVG favicon, the site header, the dashboard and the ImageResponse images (apple icon, social cards, `favicon.ico`) all draw the same shape.
