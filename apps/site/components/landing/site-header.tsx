import { Mark } from "@/components/mark"
import { site } from "@/lib/site"

const PILL =
  "h-8 items-center rounded-full px-3 text-[13px] text-muted transition-[color,background-color,scale] duration-100 hover:bg-white/[0.08] hover:text-fg active:scale-[0.97]"

export function SiteHeader() {
  return (
    <header className="site-header sticky top-0 z-20 border-b border-white/[0.08] bg-[#08090acc] backdrop-blur-[20px]">
      <div className="mx-auto flex h-14 max-w-[1200px] items-center justify-between px-4 sm:h-16 sm:px-6 lg:px-8">
        <a href="/" className="flex min-w-0 items-center gap-2.5 rounded text-[15px] font-[590] tracking-[-0.011em]">
          <Mark className="size-6 shrink-0 text-fg" />
          <span className="truncate">{site.name}</span>
        </a>
        <nav aria-label="Main" className="flex shrink-0 items-center gap-1">
          <a href="/docs" className={`flex ${PILL}`}>
            Docs
          </a>
          <a href={site.repo} className={`hidden sm:flex ${PILL}`}>
            GitHub ↗
          </a>
        </nav>
      </div>
    </header>
  )
}
