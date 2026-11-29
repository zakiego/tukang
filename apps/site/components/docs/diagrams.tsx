import { Container, DoorOpen, Hourglass, LayoutDashboard, type LucideIcon, Play, RefreshCw, Server, Trash2 } from "lucide-react"
import type { ReactNode } from "react"

// The docs diagrams (docs/style/writing.md, Docs pages: a diagram is a drawn
// component with an icon on each box). Everything stacks in one column, so
// nothing scrolls sideways at 390px. The drawing is hidden from assistive
// tech, and the MDX children are its text description, read once and kept in
// the per-page Markdown export.

type IconType = LucideIcon | (({ className }: { className?: string }) => ReactNode)

function Diagram({ children, description }: { children: ReactNode; description: ReactNode }) {
  return (
    <figure className="not-prose my-6">
      <div className="rounded-xl border border-fd-border bg-fd-card p-4 sm:p-6">
        <div aria-hidden="true" className="mx-auto flex w-full max-w-md flex-col">
          {children}
        </div>
      </div>
      <figcaption className="sr-only">{description}</figcaption>
    </figure>
  )
}

function Node({ icon: Icon, title, detail, accent = false }: { icon: IconType; title: ReactNode; detail?: ReactNode; accent?: boolean }) {
  return (
    <div className="flex min-w-0 items-center gap-3 rounded-lg border border-fd-border bg-fd-background px-3 py-2.5">
      <span
        className={`flex size-8 shrink-0 items-center justify-center rounded-md bg-fd-muted ${accent ? "text-[#e8b04a]" : "text-fd-foreground"}`}
      >
        <Icon className="size-4" />
      </span>
      <span className="flex min-w-0 flex-col">
        <span className="text-sm font-medium text-fd-foreground">{title}</span>
        {detail ? (
          <span translate="no" className="font-mono text-xs break-words text-fd-muted-foreground">
            {detail}
          </span>
        ) : null}
      </span>
    </div>
  )
}

function Arrow({ label }: { label?: ReactNode }) {
  return (
    <div className="flex items-center gap-3 py-1 pl-[27px]">
      <span className="flex flex-col items-center">
        <span className="h-4 w-px bg-fd-muted-foreground" />
        <span className="size-0 border-x-[5px] border-t-[6px] border-x-transparent border-t-fd-muted-foreground" />
      </span>
      {label ? <span className="text-xs text-fd-muted-foreground">{label}</span> : null}
    </div>
  )
}

function Group({ icon: Icon, label, children }: { icon: IconType; label: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col rounded-xl border border-dashed border-fd-muted-foreground/50 p-3">
      <div className="mb-3 flex items-center gap-1.5 text-xs font-medium text-fd-muted-foreground">
        <Icon className="size-3.5 shrink-0" />
        {label}
      </div>
      {children}
    </div>
  )
}

// GitHub's mark (Simple Icons): a third-party service shows its real logo.
function GitHubIcon({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" className={className}>
      <path d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12" />
    </svg>
  )
}

/** Overview: where the parts run and who talks to whom. */
export function SetupDiagram({ children }: { children: ReactNode }) {
  return (
    <Diagram description={children}>
      <Node icon={GitHubIcon} title="GitHub Actions" detail="a job queued for [self-hosted, tukang]" />
      <Arrow label="polled every 30 s" />
      <Group icon={Server} label="Your Docker host">
        <Node icon={LayoutDashboard} title="tukang serve" detail="poller, gate, dashboard on :8080" accent />
        <Arrow label="starts one per job, same image" />
        <Node icon={Container} title="Runner container" detail="tukang-job-<short-name>" />
      </Group>
      <Arrow label="takes the job, then exits" />
      <Node icon={GitHubIcon} title="GitHub Actions" detail="the job's result" />
    </Diagram>
  )
}

/** How it works: the states one job passes through. */
export function JobLifeDiagram({ children }: { children: ReactNode }) {
  return (
    <Diagram description={children}>
      <Node icon={RefreshCw} title="Starting runner" detail="register a JIT runner, start its container" />
      <Arrow />
      <Node icon={Hourglass} title="Waiting for GitHub" detail="up to TUKANG_IDLE_TIMEOUT, 10m" />
      <Arrow label="the hook reports the job" />
      <Node icon={DoorOpen} title="Waiting for the gate" detail="TUKANG_GATE prints go" accent />
      <Arrow />
      <Node icon={Play} title="Running" detail="the job's steps" />
      <Arrow label="the container exits" />
      <Node icon={Trash2} title="Cooling down" detail="container removed, TUKANG_COOLDOWN, 30s" />
    </Diagram>
  )
}
