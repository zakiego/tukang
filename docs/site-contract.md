# Tukang site: design contract

The contract for `apps/site`: the landing page and the docs. Written before building, and the finish gate checks against it. The shared look is in `docs/style/ui.md`. This file only holds what is specific to Tukang.

## Audience and task

Engineers who run GitHub Actions on private repos and want the jobs on a machine they already own, without paying per minute and without a runner sitting idle all day.

Primary task: understand in one screen what Tukang does with a job, then find the quick start.

## Category default and its opposite

- Default: a "self-hosted CI runners" SaaS landing with a pricing table, a minutes-saved calculator and a logo strip.
- Predictable opposite: a README rendered as a page.
- Neither. Tukang's own idea is the craftsman who shows up for one job and leaves the workshop clean. The first screen shows one job from queue to gone: queued on GitHub, a container starts on your host, waits for GitHub and the gate, runs, and is removed, ending on "0 job containers".

## Landing page shape

The section order is the one in `docs/style/ui.md`. For Tukang:

- Hero: the headline "Run GitHub Actions jobs on your own Docker host", one sentence, one pill to `/docs`, and the job demo in a framed stage.
- Middle: "Nothing runs while CI is idle" (the four steps and the measured numbers), "Hold a job until your host is ready" (the gate), "One image, one dashboard" (what the dashboard shows and what's in the image).
- Closing: "Tukang is Indonesian for a craftsman", its sentence, and two pills to `/docs` and `/docs/self-hosting`.

## Content rules

- One headline, one sentence, one visual, one call to action in the hero, and the two closing pills. Facts only: the numbers measured with Tukang's predecessor on a Mac mini M4 with OrbStack, and the image size of the current build. No invented customers, users, prices or numbers. No sign-up and no pricing.
- The demo's state labels are the dashboard's (`apps/server/internal/dashboard/index.html`), in the order `apps/server/internal/supervisor/supervisor.go` moves through them.
- Public copy: no other people's names, home paths, internal hostnames or IPs, and no other projects of the author. Examples use `acme/web` and `you/your-repo`.

## Look

Follows `docs/style/ui.md`. Specific to Tukang:

- Accent amber `#e8b04a`, and the worker mark from the dashboard: an amber hard hat with a ridge, over a face.

## Docs

- Dark only, like the landing.
- The docs use the landing's palette (`apps/site/app/globals.css`).
- Every page leads with a working command or config, with values that match the code's defaults.

## States and sizes

Static page, so no loading or error states. Works at 390, 768, 1024 and 1440 wide. On a phone the copy comes first, and the job demo with its caption fits in one screen.
