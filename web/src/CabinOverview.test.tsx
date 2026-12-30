import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/preact'
import { CabinOverview, placeSeat } from './CabinOverview'

describe('CabinOverview', () => {
  afterEach(cleanup)

  const seats = (c: Element) => Array.from(c.querySelectorAll('rect[data-letter]'))

  it.each([
    ['23C', '3-3', 30, 6, '23', 'C', 'Row 23 · Seat C'],
    ['41J', '3-4-3', 41, 10, '41', 'J', 'Row 41 · Seat J'],
    ['3A', '3-3', 30, 6, '3', 'A', 'Row 3 · Seat A'],
    ['099K', '3-4-3', 99, 10, '99', 'K', 'Row 99 · Seat K'],
  ])('with seat %s, draws %s and marks only that seat', (seat, layout, rows, across, row, letter, caption) => {
    const { container } = render(<CabinOverview seat={seat} />)
    expect(container.querySelector('svg')?.getAttribute('data-layout')).toBe(layout)
    expect(container.querySelector('svg')?.getAttribute('aria-hidden')).toBe('true')
    expect(seats(container)).toHaveLength(rows * across)
    const marked = screen.getAllByTestId('cabin-seat')
    expect(marked).toHaveLength(1)
    expect(marked[0].getAttribute('data-row')).toBe(row)
    expect(marked[0].getAttribute('data-letter')).toBe(letter)
    expect(marked[0].getAttribute('class')).toContain('fill-accent')
    expect(seats(container).filter((s) => s.getAttribute('class')?.includes('fill-accent'))).toHaveLength(1)
    expect(screen.getByTestId('cabin-caption').textContent).toBe(caption)
  })

  it('draws the front row next to the nose, on the left', () => {
    const { container } = render(<CabinOverview seat="3A" />)
    const x = (r: string) => Math.min(...seats(container).filter((s) => s.getAttribute('data-row') === r).map((s) => Number(s.getAttribute('x'))))
    expect(x('1')).toBeLessThan(x('3'))
    expect(x('3')).toBeLessThan(x('4'))
    expect(Number(screen.getByTestId('cabin-seat').getAttribute('x'))).toBe(x('3'))
  })

  it.each([[''], [null], [undefined], ['23L'], ['23I'], ['23Z'], ['100A'], ['0A'], ['23'], ['C23']])(
    'with seat %j, draws nothing',
    (seat) => {
      const { container } = render(<CabinOverview seat={seat} />)
      expect(container.innerHTML).toBe('')
      expect(placeSeat(seat)).toBeNull()
    },
  )
})
