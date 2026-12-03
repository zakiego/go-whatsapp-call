import { render, screen, within } from "@testing-library/react"
import { expect, test } from "vitest"
import Home from "@/app/(home)/page"

test("the page has one h1, the experimental tag and every section named", () => {
  render(<Home />)
  expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1)
  expect(screen.getByText("Experimental")).toBeTruthy()
  for (const name of ["One function call", "Six small packages", "Read this before you call", "Ring, play, hang up"]) {
    expect(screen.getByRole("region", { name })).toBeTruthy()
  }
})

test("the header and footer link to the docs, the changelog and GitHub", () => {
  render(<Home />)
  const header = within(screen.getByRole("navigation", { name: "Main" }))
  expect(header.getAllByRole("link").map((a) => a.getAttribute("href"))).toEqual(["/docs", "https://github.com/zakiego/go-whatsapp-call"])

  const footer = within(screen.getByRole("contentinfo"))
  expect(footer.getByRole("link", { name: "Zakiego" }).getAttribute("href")).toBe("https://zakiego.com")
  expect(screen.getByRole("contentinfo").textContent).toContain("built by Zakiego")
  const nav = within(footer.getByRole("navigation", { name: "Footer" }))
  expect(nav.getAllByRole("link").map((a) => a.textContent)).toEqual(["Docs", "Changelog", "GitHub ↗"])
})

test("every package card links into the docs", () => {
  render(<Home />)
  const links = within(screen.getByRole("region", { name: "Six small packages" })).getAllByRole("link")
  expect(links).toHaveLength(6)
  for (const a of links) expect(a.getAttribute("href")).toMatch(/^\/docs\//)
})

test("the closing section offers the docs first, then the quick start", () => {
  render(<Home />)
  const closing = within(screen.getByRole("region", { name: "Ring, play, hang up" }))
  expect(closing.getAllByRole("link").map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
    ["Read the docs", "/docs"],
    ["Quick start", "/docs/quickstart"],
  ])
})

test("copy has no em dashes, no real-looking numbers and no trailing period on headings", () => {
  const { container } = render(<Home />)
  expect(container.textContent).not.toContain("\u2014")
  for (const m of container.textContent?.match(/\b62\d{9,12}\b/g) ?? []) expect(m).toBe("6281234567890")
  for (const heading of screen.getAllByRole("heading")) {
    expect(heading.textContent?.trim().endsWith(".")).toBe(false)
  }
})
