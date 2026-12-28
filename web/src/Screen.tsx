import type { ReactNode } from 'react'

// One screen of the 600x600 display: black (see-through) ground, light text.
export function Screen({ title, children }: { title: string; children: ReactNode }) {
  return (
    <main className="mx-auto flex min-h-[600px] w-[600px] max-w-full flex-col gap-3 p-4">
      <h1 className="text-accent text-xl font-bold tracking-wide uppercase">{title}</h1>
      {children}
    </main>
  )
}
