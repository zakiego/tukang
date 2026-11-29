import { Button } from "@ui-sdk/react/button"

const STEPS = [
  { title: "Polls GitHub", body: "Asks every 30 s for jobs queued for your label, per repo.", href: "/docs/how-it-works" },
  { title: "Starts one runner", body: "Registers a just-in-time runner and starts its container.", href: "/docs/how-it-works" },
  { title: "Runs the job", body: "The runner takes exactly one job, then exits.", href: "/docs/workflows" },
  { title: "Cleans up", body: "Removes the container and records the result.", href: "/docs/dashboard" },
]

// Measured with the shell script Tukang grew out of, on a Mac mini M4 with OrbStack.
const NUMBERS = [
  { value: "0", unit: "", label: "Runner containers while CI is idle, down from 8" },
  { value: "30–45", unit: "s", label: "Added before a job starts" },
  { value: "960", unit: "/h", label: "GitHub API calls for 8 repos, of 5,000" },
]

const GATE_EXAMPLE = [
  { key: "TUKANG_GATE", value: "ssh -i /run/secrets/gate_key lock@build-host" },
  { key: "TUKANG_GATE_WAIT", value: "50m" },
]

const DASHBOARD = ["Every repo and its runner’s state", "The last 100 jobs with their result", "Memory per job container", "Activity log and API budget"]

const IMAGE = ["GitHub’s runner image", "Ubuntu 24.04", "build-essential", "Node 24", "openssh-client", "tukang"]

function SectionHead({ id, title, children }: { id?: string; title: string; children?: React.ReactNode }) {
  return (
    <div className="grid gap-4 md:grid-cols-2 md:gap-8">
      <h2
        id={id}
        className="scroll-mt-24 text-[28px] leading-8 font-[510] tracking-[-0.022em] text-balance md:text-[48px] md:leading-[48px]"
      >
        {title}
      </h2>
      {children ? (
        <p className="max-w-[520px] text-[15px] leading-6 text-muted md:pt-2 md:text-[17px] md:leading-[27px]">
          {children}
        </p>
      ) : null}
    </div>
  )
}

const DOC_LINK =
  "text-fg underline decoration-faint underline-offset-[0.2em] transition-[text-decoration-color] duration-250 hover:decoration-fg"

export function PerJob() {
  return (
    <section aria-labelledby="per-job" className="border-t border-white/[0.08]">
      <div className="mx-auto max-w-[1200px] px-4 sm:px-6 lg:px-8 py-24 md:py-32">
        <SectionHead id="per-job" title="Nothing runs while CI is idle">
          Every job starts from a clean container, so nothing leaks from one run into the next.
        </SectionHead>
        <ol className="mt-12 grid gap-px overflow-hidden rounded-xl border border-white/[0.06] bg-white/[0.06] sm:grid-cols-2 md:mt-20 lg:grid-cols-4">
          {STEPS.map((step, i) => (
            <li key={step.title} className="bg-ink">
              <a href={step.href} className="group flex h-full flex-col gap-2 p-5 transition-colors duration-150 hover:bg-panel">
                <span className="font-mono text-[12px] text-muted tabular-nums">0{i + 1}</span>
                <span className="text-[15px] font-[510] text-fg">{step.title}</span>
                <span className="text-[14px] leading-[22px] text-muted">{step.body}</span>
              </a>
            </li>
          ))}
        </ol>
        <dl className="mt-16 grid gap-y-10 sm:grid-cols-3">
          {NUMBERS.map((n, i) => (
            <div key={n.label} className={`flex flex-col-reverse gap-3 pr-4 ${i > 0 ? "sm:border-l sm:border-white/[0.08] sm:pl-8" : ""}`}>
              <dt className="text-[13px] leading-5 text-pretty text-muted">{n.label}</dt>
              <dd className="text-[40px] leading-none font-[510] tracking-[-0.022em] tabular-nums md:text-[56px]">
                {n.value}
                {n.unit ? <span className="ml-1 text-[0.4em] text-muted">{n.unit}</span> : null}
              </dd>
            </div>
          ))}
        </dl>
        <p className="mt-8 text-[13px] text-muted">
          Measured with the shell script Tukang grew out of, on a Mac mini M4 running OrbStack.
        </p>
      </div>
    </section>
  )
}

export function Gate() {
  return (
    <section aria-labelledby="gate" className="border-t border-white/[0.08]">
      <div className="mx-auto max-w-[1200px] px-4 sm:px-6 lg:px-8 py-24 md:py-32">
        <SectionHead id="gate" title="Hold a job until your host is ready">
          A gate is any command you choose. The job starts when it prints <code className="font-mono text-fg-2">go</code>,
          and keeps what the command holds until the job ends.{" "}
          <a href="/docs/gate" className={DOC_LINK}>
            How the gate works →
          </a>
        </SectionHead>
        <div className="mt-12 grid gap-10 md:mt-20 lg:grid-cols-2 lg:gap-16">
          <pre className="min-w-0 self-start rounded-lg border border-white/5 bg-code px-4 py-4 font-mono text-[13px] leading-[21px] break-words whitespace-pre-wrap text-syn-text">
            {GATE_EXAMPLE.map((line) => (
              <span key={line.key} className="block">
                <span className="text-syn-type">{line.key}</span>=<span className="text-syn-str">{line.value}</span>
              </span>
            ))}
          </pre>
          <ul className="text-[15px] leading-6">
            {[
              ["Prints go", "The job starts"],
              ["Exits first", "The job fails with the command’s last error line"],
              ["Job ends", "Tukang closes its stdin and lets it go"],
            ].map(([when, then]) => (
              <li key={when} className="grid gap-1 border-t border-white/[0.06] py-4 last:border-b md:grid-cols-2 md:gap-8">
                <span className="font-[510] text-fg">{when}</span>
                <span className="font-mono text-[13px] text-muted">→ {then}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  )
}

export function OneImage() {
  return (
    <section aria-labelledby="one-image" className="border-t border-white/[0.08]">
      <div className="mx-auto max-w-[1200px] px-4 sm:px-6 lg:px-8 py-24 md:py-32">
        <SectionHead id="one-image" title="One image, one dashboard">
          The same image serves the dashboard and runs every job, so they never drift apart.{" "}
          <a href="/docs/self-hosting" className={DOC_LINK}>
            Host it →
          </a>
        </SectionHead>
        <div className="mt-12 grid gap-10 md:mt-20 lg:grid-cols-2 lg:gap-16">
          <a
            href="/docs/dashboard"
            className="group rounded-xl border border-white/[0.06] bg-panel p-5 transition-colors duration-150 hover:border-white/[0.12]"
          >
            <p className="font-mono text-[12px] text-muted uppercase">Dashboard</p>
            <ul className="mt-4 flex flex-col gap-2.5 text-[15px] text-fg-2">
              {DASHBOARD.map((d) => (
                <li key={d}>{d}</li>
              ))}
            </ul>
          </a>
          <a
            href="/docs/self-hosting"
            className="group rounded-xl border border-white/[0.06] bg-panel p-5 transition-colors duration-150 hover:border-white/[0.12]"
          >
            <p className="font-mono text-[12px] text-muted uppercase">Inside the image · 1.73 GB</p>
            <ul className="mt-4 flex flex-wrap gap-x-5 gap-y-2 font-mono text-[13px] text-muted">
              {IMAGE.map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
            <pre className="mt-6 rounded-lg border border-white/5 bg-code px-4 py-3 font-mono text-[13px] leading-[21px] whitespace-pre-wrap text-syn-text">
              docker compose up -d --build
            </pre>
          </a>
        </div>
      </div>
    </section>
  )
}

export function Name() {
  return (
    <section aria-labelledby="name" className="border-t border-white/[0.08]">
      <div className="mx-auto flex max-w-[1200px] flex-col items-center px-4 py-28 text-center sm:px-6 lg:px-8 md:py-40">
        <h2
          id="name"
          className="text-[clamp(2rem,1.2rem+3.6vw,4rem)] leading-[1.08] font-[510] tracking-[-0.022em] text-balance"
        >
          Tukang is Indonesian for a craftsman
        </h2>
        <p className="mt-4 text-[15px] leading-6 text-muted md:text-[17px]">
          It shows up for the job, does it, and leaves the workshop clean.
        </p>
        <div className="mt-10 flex flex-wrap justify-center gap-3">
          <Button
            render={<a href="/docs" />}
            className="inline-flex h-11 items-center rounded-full bg-invert px-5 text-base font-[510] text-ink transition-[background-color,scale] duration-150 ease-[cubic-bezier(.25,.46,.45,.94)] hover:bg-white active:scale-[0.97]"
          >
            Read the docs
          </Button>
          <Button
            render={<a href="/docs/self-hosting" />}
            className="inline-flex h-11 items-center rounded-full px-5 text-base font-[510] text-fg shadow-[inset_0_0_0_1px_rgba(255,255,255,0.14)] transition-[background-color,scale] duration-150 ease-[cubic-bezier(.25,.46,.45,.94)] hover:bg-white/[0.08] active:scale-[0.97]"
          >
            Host it yourself
          </Button>
        </div>
      </div>
    </section>
  )
}
