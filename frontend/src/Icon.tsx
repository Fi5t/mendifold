const paths = {
  sun: 'M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.4 1.4m11.2 11.2L19 19M5 19l1.4-1.4M17.6 6.4 19 5',
  moon: 'M21 14A9.2 9.2 0 1 1 10 3a7.8 7.8 0 0 0 11 11Z',
  folder: 'M3 17V5h7l2 3h9v3M2 19l3-8h17l-3 9H2Z',
  layers: 'M2 7l10-5 10 5-10 5z M2 12l10 5 10-5 M2 17l10 5 10-5',
  edge: 'M3 19L11 4l10 15H3ZM11 4l2 15M5 16l15-2',
  fit: 'M3 9V3h6 M15 3h6v6 M21 15v6h-6M9 21H3v-6',
  plus: 'M5 12h14M12 5v14',
  minus: 'M5 12h14',
  prev: 'M15 6l-6 6 6 6',
  next: 'M9 6l6 6-6 6',
  target: 'M12 2v5m0 10v5M2 12h5m10 0h5M20 12a8 8 0 1 1-16 0 8 8 0 1 1 16 0',
  error: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M12 6v7m0 4v.1',
  warning: 'M12 3 1.8 21h20.4ZM12 9v5m0 3v.1',
  check: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M7.5 12l3 3 6-6',
  save: 'M12 2v13m-5-5 5 5 5-5M3 15v6h18v-6',
  cube: 'M12 2 3 7v10l9 5 9-5V7ZM3 7l9 5 9-5M12 12v10',
  tool: 'M14 3a6 6 0 0 0-5 8L3 17a2.8 2.8 0 0 0 4 4l6-6a6 6 0 0 0 8-7l-4 4-4-1-1-4 4-4Z',
}

export function Icon({ name, color = 'currentColor' }: { name: keyof typeof paths; color?: string }) {
  return (
    <svg aria-hidden="true" style={{ color }} viewBox="0 0 24 24">
      <path d={paths[name]} />
    </svg>
  )
}

export function Logo() {
  return (
    <img className="logo" src="/facet.png" width={32} height={32} alt="Mendifold" draggable={false} />
  )
}
