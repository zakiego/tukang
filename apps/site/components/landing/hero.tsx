import { Button } from "@ui-sdk/react/button"
import { JobStage } from "./job-stage"

export function Hero() {
  return (
    <section aria-labelledby="hero" className="mx-auto max-w-[1200px] px-4 sm:px-6 lg:px-8 pt-12 pb-24 md:pt-20 md:pb-32">
      <p className="enter mb-5 flex h-[26px] w-fit items-center gap-1.5 rounded-full bg-white/[0.04] pr-[11px] pl-[9px] text-[12px] font-[510] text-[#d0d6e0] shadow-[inset_0_0_0_1px_rgb(255_255_255/0.12)]">
        <span aria-hidden="true" className="size-1.5 rounded-full bg-[#e2b340] shadow-[0_0_0_3px_rgb(226_179_64/0.16)]" />
        Experimental
      </p>
      <h1
        id="hero"
        className="-ml-0.5 max-w-[820px] text-[clamp(2.375rem,1.4rem+4vw,4rem)] leading-[1.05] font-[510] tracking-[-0.022em] text-balance"
      >
        <span className="enter-blur inline-block">Run GitHub Actions jobs</span>{" "}
        <span className="enter-blur inline-block [--delay:80ms]">on your own Docker host</span>
      </h1>
      <p className="enter mt-5 max-w-[520px] text-[15px] text-pretty leading-6 text-muted [--delay:200ms] md:text-[17px] md:leading-[27px]">
        Each queued job gets a fresh runner container that’s gone when the job ends
      </p>
      <Button
        render={<a href="/docs" />}
        className="enter mt-8 inline-flex h-8 items-center rounded-full bg-invert px-3 text-[13px] font-[510] text-ink shadow-[0_3px_2px_#0000000a,0_1px_1px_#00000012,0_0_1px_#00000014] transition-[background-color,scale] duration-150 ease-[cubic-bezier(.25,.46,.45,.94)] [--delay:260ms] hover:bg-white active:scale-[0.97]"
      >
        Read the docs
      </Button>
      <JobStage />
    </section>
  )
}
