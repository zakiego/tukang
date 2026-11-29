import { act, fireEvent, render, screen, within } from "@testing-library/react"
import { createAgent } from "@ui-sdk/react/agent"
import { expect, test } from "vitest"
import Home from "@/app/(home)/page"
import { CAPTIONS, JobStage, STATES, T, snapshot } from "@/components/landing/job-stage"
import { media } from "./setup"

const SECTIONS = ["Nothing runs while CI is idle", "Hold a job until your host is ready", "One image, one dashboard", "Tukang is Indonesian for a craftsman"]

test("an agent can find every control by name", () => {
  const agent = createAgent()
  render(<Home />)

  const components = agent.snapshot().filter((entry) => !entry.offPage && entry.component !== "more")
  expect(components.length).toBeGreaterThan(0)
  for (const entry of components) {
    expect(entry.label, `${entry.component} ${entry.ref} has no name`).toBeTruthy()
  }
})

test("the page has one h1 and every section is named", () => {
  render(<Home />)
  expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1)
  for (const name of SECTIONS) {
    expect(screen.getByRole("region", { name })).toBeTruthy()
  }
})

test("the header and footer link to the docs, the changelog and GitHub", () => {
  render(<Home />)
  const header = within(screen.getByRole("navigation", { name: "Main" }))
  expect(header.getAllByRole("link").map((a) => a.getAttribute("href"))).toEqual(["/docs", "https://github.com/zakiego/tukang"])

  const footer = within(screen.getByRole("contentinfo"))
  expect(footer.getByText("tukang.zakiego.com")).toBeTruthy()
  expect(footer.getByRole("link", { name: "Zakiego" }).getAttribute("href")).toBe("https://zakiego.com")
  const nav = within(footer.getByRole("navigation", { name: "Footer" }))
  expect(nav.getAllByRole("link").map((a) => a.textContent)).toEqual(["Docs", "Changelog", "GitHub ↗"])
})

test("every card in the middle sections links to the docs", () => {
  render(<Home />)
  for (const name of SECTIONS.slice(0, 3)) {
    const links = within(screen.getByRole("region", { name })).getAllByRole("link")
    expect(links.length).toBeGreaterThan(0)
    for (const link of links) expect(link.getAttribute("href")).toMatch(/^\/docs\//)
  }
})

test("the closing section offers the docs and self-hosting", () => {
  render(<Home />)
  const closing = within(screen.getByRole("region", { name: SECTIONS[3] }))
  expect(closing.getAllByRole("link").map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
    ["Read the docs", "/docs"],
    ["Host it yourself", "/docs/self-hosting"],
  ])
})

test("copy has no em dashes and no trailing period on headings", () => {
  const { container } = render(<Home />)
  expect(container.textContent).not.toContain("\u2014")
  for (const heading of screen.getAllByRole("heading")) {
    expect(heading.textContent?.trim().endsWith(".")).toBe(false)
  }
})

test("the demo starts with no job and no container", () => {
  expect(snapshot(0)).toMatchObject({ step: 0, chars: 0, queued: false, container: -1, github: "waiting", row: false, fading: false })
})

test("the container walks the supervisor's states in order, then goes away", () => {
  const seen = [T.start, T.waitJob, T.waitGate, T.run].map((t) => snapshot(t).container)
  expect(seen).toEqual([0, 1, 2, 3])
  expect(STATES).toEqual(["Starting runner", "Waiting for GitHub", "Waiting for the gate", "Running"])
  expect(snapshot(T.run).github).toBe("in-progress")
  expect(snapshot(T.done)).toMatchObject({ container: 4, github: "success" })
})

test("the caption is typed before the container starts", () => {
  expect(snapshot(T.c1End).chars).toBe(CAPTIONS[1].length)
  expect(snapshot(T.c1End).container).toBe(-1)
  expect(snapshot(T.start).container).toBe(0)
})

test("the stage rewinds to empty while hidden, then fades back in", () => {
  expect(snapshot(T.hidden)).toMatchObject({ container: -1, row: false, fading: true })
  expect(snapshot(T.end - 1)).toMatchObject({ container: -1, row: false, fading: false })
})

test("reduced motion shows the finished job with no pause button", () => {
  media.reduced = true
  const { container } = render(<JobStage />)
  expect(screen.queryByRole("button", { name: /demo/i })).toBeNull()
  expect(container.textContent).toContain(CAPTIONS[2])
  expect(container.textContent).toContain("0 job containers")
  expect(container.textContent).toContain("success")
  expect(container.querySelector("[data-fading]")).toBeNull()
})

test("the demo can be paused and played again", () => {
  render(<JobStage />)
  act(() => fireEvent.click(screen.getByRole("button", { name: "Pause demo" })))
  expect(screen.getByRole("button", { name: "Play demo" })).toBeTruthy()
  act(() => fireEvent.click(screen.getByRole("button", { name: "Play demo" })))
  expect(screen.getByRole("button", { name: "Pause demo" })).toBeTruthy()
})
