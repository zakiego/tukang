"use client"

import { Button } from "@ui-sdk/react/button"
import { useRef, useState } from "react"
import { useLoopClock } from "@/lib/use-loop-clock"

const CHAR_MS = 50
export const CAPTIONS = [
  "A job is queued for the tukang label",
  "Tukang starts one runner container for it",
  "The job runs, then the container is removed",
]

// The container's states, in the order apps/server/internal/supervisor/supervisor.go
// moves through them. The labels are the dashboard's own.
export const STATES = ["Starting runner", "Waiting for GitHub", "Waiting for the gate", "Running"] as const

export const T = (() => {
  const type = (s: string) => s.length * CHAR_MS
  const c0 = 0
  const c0End = c0 + type(CAPTIONS[0])
  const inStart = c0End + 150
  const c1 = inStart + 650
  const c1End = c1 + type(CAPTIONS[1])
  const start = c1End + 100
  const waitJob = start + 700
  const waitGate = waitJob + 900
  const run = waitGate + 1100
  const c2 = run + 1500
  const c2End = c2 + type(CAPTIONS[2])
  const done = c2End + 100
  const outStart = done + 400
  const row = outStart + 550
  const fade = row + 3200
  // The stage rewinds to its empty state while hidden, then fades back in.
  const hidden = fade + 320
  const end = hidden + 900
  return { c0, c0End, inStart, c1, c1End, start, waitJob, waitGate, run, c2, c2End, done, outStart, row, fade, hidden, end }
})()

export type Snap = {
  step: number
  chars: number
  queued: boolean
  packetIn: boolean
  // -1 before the container exists, 0 to 3 for STATES, 4 once it's removed.
  container: number
  github: "waiting" | "queued" | "in-progress" | "success"
  packetOut: boolean
  row: boolean
  fading: boolean
}

export function snapshot(t: number): Snap {
  if (t >= T.hidden) return { ...frame(0), fading: t < T.end - 300 }
  return frame(t)
}

function frame(t: number): Snap {
  const step = t >= T.c2 ? 2 : t >= T.c1 ? 1 : 0
  const startAt = [T.c0, T.c1, T.c2][step]
  const chars = Math.min(CAPTIONS[step].length, Math.floor((t - startAt) / CHAR_MS))
  const container =
    t >= T.done ? 4 : t >= T.run ? 3 : t >= T.waitGate ? 2 : t >= T.waitJob ? 1 : t >= T.start ? 0 : -1
  return {
    step,
    chars,
    queued: t >= T.c0End,
    packetIn: t >= T.inStart,
    container,
    github: t >= T.done ? "success" : t >= T.run ? "in-progress" : t >= T.c0End ? "queued" : "waiting",
    packetOut: t >= T.outStart,
    row: t >= T.row,
    fading: t >= T.fade,
  }
}

const same = (a: Snap, b: Snap) => (Object.keys(a) as (keyof Snap)[]).every((k) => a[k] === b[k])

export function JobStage() {
  const ref = useRef<HTMLDivElement>(null)
  const [paused, setPaused] = useState(false)
  const { state: s, reduced } = useLoopClock(ref, T.end, snapshot, same, T.fade - 1, paused)
  const caption = reduced ? CAPTIONS[2] : CAPTIONS[s.step].slice(0, s.chars)

  return (
    <figure
      ref={ref}
      aria-label="One job on Tukang: a job is queued on GitHub, Tukang starts a runner container, the container waits for the job and the gate, runs it, and is removed."
      className="stage enter relative mt-10 overflow-hidden rounded-2xl [--delay:360ms] [--dur:800ms] md:mt-14"
    >
      <div aria-hidden="true" className="stage-dots pointer-events-none absolute inset-0" />
      <Corners />
      {reduced ? null : (
        <Button
          aria-label={paused ? "Play demo" : "Pause demo"}
          onClick={() => setPaused((p) => !p)}
          className="absolute top-4 right-6 z-10 flex size-6 items-center justify-center rounded-full text-muted transition-[color,background-color,scale] duration-150 ease-[cubic-bezier(.25,.46,.45,.94)] hover:bg-white/[0.08] hover:text-fg active:scale-[0.97] motion-reduce:hidden md:top-10 md:right-10"
        >
          {paused ? <PlayGlyph /> : <PauseGlyph />}
        </Button>
      )}
      <div
        aria-hidden="true"
        data-fading={s.fading || undefined}
        className="relative flex flex-col gap-3 p-4 transition-opacity duration-300 ease-[cubic-bezier(.215,.61,.355,1)] data-[fading]:opacity-0 md:gap-6 md:p-10"
      >
        <div className="flex h-6 items-center gap-3 pr-8 font-mono text-[12px] text-muted">
          <span className="tabular-nums">0{reduced ? 3 : s.step + 1}/03</span>
          <span className="text-fg-2">{caption}</span>
        </div>
        <div className="grid grid-cols-[minmax(0,1fr)] items-center lg:grid-cols-[minmax(0,1fr)_32px_minmax(0,280px)_32px_minmax(0,1fr)] xl:grid-cols-[minmax(0,1fr)_48px_minmax(0,300px)_48px_minmax(0,1fr)]">
          <GitHubCard s={s} />
          <Wire on={s.packetIn} />
          <Host s={s} />
          <Wire on={s.packetOut} />
          <Dashboard s={s} />
        </div>
      </div>
      <figcaption className="sr-only">
        While no job is queued, no runner container exists. Each job gets a fresh container that is removed when the job
        ends.
      </figcaption>
    </figure>
  )
}

function Corners() {
  const c = "absolute size-3 border-line-3"
  return (
    <div aria-hidden="true" className="pointer-events-none">
      <span className={`${c} top-3 left-3 border-t border-l`} />
      <span className={`${c} top-3 right-3 border-t border-r`} />
      <span className={`${c} bottom-3 left-3 border-b border-l`} />
      <span className={`${c} right-3 bottom-3 border-r border-b`} />
    </div>
  )
}

const GITHUB_TEXT = { waiting: "Not started", queued: "Queued", "in-progress": "In progress", success: "Success" }

function GitHubCard({ s }: { s: Snap }) {
  return (
    <div
      data-on={s.queued || undefined}
      className="rounded-xl border border-line bg-panel transition-colors duration-300 data-[on]:border-line-3"
    >
      <div className="flex h-10 items-center justify-between gap-3 border-b border-line px-4 font-mono text-[12px]">
        <span className="flex items-center gap-2 text-fg-2">
          <GitHubGlyph />
          acme/web
        </span>
        <span className="text-muted">push · main</span>
      </div>
      <pre className="hidden overflow-hidden px-4 py-3 font-mono text-[11px] leading-[18px] text-syn-text sm:block xl:text-[12px] xl:leading-5">
        <span className="text-syn-type">test</span>:{"\n"}
        {"  "}
        <span className="text-syn-type">runs-on</span>: [self-hosted, <span className="text-syn-str">tukang</span>]{"\n"}
        {"  "}
        <span className="text-syn-type">steps</span>: <span className="text-muted">…</span>
      </pre>
      <div className="flex items-center gap-2 px-4 py-2.5 text-[12px] sm:border-t sm:border-line">
        <span
          data-state={s.github}
          className="size-2 rounded-full bg-line-3 transition-colors duration-300 data-[state=in-progress]:bg-accent data-[state=queued]:bg-faint data-[state=success]:bg-ok"
        />
        <span className="text-fg-2">CI · test</span>
        <span className="ml-auto text-muted">{GITHUB_TEXT[s.github]}</span>
      </div>
    </div>
  )
}

function Wire({ on }: { on: boolean }) {
  return (
    <div className="relative mx-auto h-6 w-px lg:h-px lg:w-full">
      <div className="absolute inset-0 bg-line" />
      <span className="wire-track" data-on={on || undefined}>
        <span className="absolute top-0 left-1/2 size-1.5 -translate-x-1/2 -translate-y-1/2 rounded-full bg-accent lg:top-1/2 lg:left-0" />
      </span>
    </div>
  )
}

function Host({ s }: { s: Snap }) {
  const alive = s.container >= 0 && s.container < 4
  return (
    <div data-on={alive || undefined} className="group relative mx-auto w-full py-5 sm:max-w-[420px] lg:max-w-[300px] lg:py-6">
      <HostTag className="top-0 left-1/2 -translate-x-1/2">your Docker host</HostTag>
      <div className="rounded-2xl border border-line-2 p-1.5 transition-colors duration-300 group-data-[on]:border-faint">
        <div className="flex flex-col gap-2 rounded-lg border border-code bg-well p-3 transition-colors duration-300 group-data-[on]:border-line-2 md:p-4">
          <Container name="tukang serve" detail="polls every 30s" state="up" />
          <div
            data-on={alive || undefined}
            className="grid grid-rows-[0fr] opacity-0 transition-[grid-template-rows,opacity] duration-300 ease-[cubic-bezier(.215,.61,.355,1)] data-[on]:grid-rows-[1fr] data-[on]:opacity-100"
          >
            <div className="overflow-hidden">
              <Container
                name="tukang-job-web"
                detail={alive ? STATES[s.container] : STATES[3]}
                state={s.container === 3 ? "busy" : s.container === 2 ? "gate" : "start"}
              />
            </div>
          </div>
          <p className="pt-1 font-mono text-[11px] text-muted tabular-nums">
            {alive ? "1 job container" : "0 job containers"}
          </p>
        </div>
      </div>
    </div>
  )
}

function Container({ name, detail, state }: { name: string; detail: string; state: "up" | "start" | "gate" | "busy" }) {
  return (
    <div className="flex items-center gap-2.5 rounded-md border border-line bg-panel px-3 py-2">
      <span
        data-state={state}
        className="size-2 shrink-0 rounded-full bg-faint data-[state=busy]:bg-ok data-[state=gate]:bg-accent data-[state=start]:bg-[#7a8cf0] data-[state=up]:bg-ok"
      />
      <span className="min-w-0 flex-1 truncate font-mono text-[12px] text-fg-2">{name}</span>
      <span className="shrink-0 text-[11px] text-muted">{detail}</span>
    </div>
  )
}

function HostTag({ className, children }: { className: string; children: React.ReactNode }) {
  return (
    <span className={`absolute z-10 bg-ink px-2 font-mono text-[10px] leading-5 tracking-wide text-muted uppercase ${className}`}>
      {children}
    </span>
  )
}

function Dashboard({ s }: { s: Snap }) {
  const alive = s.container >= 0 && s.container < 4
  const status = alive ? STATES[s.container] : "Idle"
  return (
    <div className="rounded-xl border border-line bg-panel">
      <div className="flex h-10 items-center justify-between border-b border-line px-4 text-[12px]">
        <span className="text-fg-2">Dashboard</span>
        <span className="font-mono text-muted tabular-nums">{alive ? 1 : 0} of 2 jobs</span>
      </div>
      <div className="flex items-center gap-2 px-4 py-3 text-[12px]">
        <span className="font-mono text-fg-2">acme/web</span>
        <span className="ml-auto text-muted">{status}</span>
      </div>
      <div className="border-t border-line px-4 py-2.5">
        <p className="text-[11px] text-muted">Recent jobs</p>
        <div
          data-on={s.row || undefined}
          className="mt-2 flex translate-y-1 items-center gap-2 text-[12px] opacity-0 transition-[opacity,translate] duration-300 ease-[cubic-bezier(.215,.61,.355,1)] data-[on]:translate-y-0 data-[on]:opacity-100"
        >
          <span className="text-fg-2">CI · test</span>
          <span className="ml-auto text-ok">success</span>
        </div>
      </div>
    </div>
  )
}

function PauseGlyph() {
  return (
    <svg viewBox="0 0 256 256" className="size-3" fill="currentColor" aria-hidden="true">
      <path d="M216 48v160a16 16 0 0 1-16 16h-40a16 16 0 0 1-16-16V48a16 16 0 0 1 16-16h40a16 16 0 0 1 16 16zM96 32H56a16 16 0 0 0-16 16v160a16 16 0 0 0 16 16h40a16 16 0 0 0 16-16V48a16 16 0 0 0-16-16z" />
    </svg>
  )
}

function PlayGlyph() {
  return (
    <svg viewBox="0 0 256 256" className="size-3" fill="currentColor" aria-hidden="true">
      <path d="M240 128a15.74 15.74 0 0 1-7.6 13.51L88.32 229.65a16 16 0 0 1-16.2.3A15.86 15.86 0 0 1 64 216.13V39.87a15.86 15.86 0 0 1 8.12-13.82 16 16 0 0 1 16.2.3l144.08 88.14A15.74 15.74 0 0 1 240 128z" />
    </svg>
  )
}

// GitHub's mark (Simple Icons), because a third-party service shows its real logo.
function GitHubGlyph() {
  return (
    <svg viewBox="0 0 24 24" className="size-3.5 shrink-0 text-muted" fill="currentColor" aria-hidden="true">
      <path d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12" />
    </svg>
  )
}
