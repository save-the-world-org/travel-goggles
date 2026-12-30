import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/preact'
import userEvent from '@testing-library/user-event'
import { BoardingView } from './BoardingView'

describe('BoardingView', () => {
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

  const text = (id: string) => screen.queryByTestId(id)?.textContent ?? null

  it('shows the gate and flight, then the seat and group in large type', () => {
    render(<BoardingView gate="B41" flight="UA 924" seat="23A" group="ZONE 2" />)
    expect(text('boarding-gate')).toBe('Gate B41')
    expect(text('boarding-flight')).toBe('UA 924')
    expect(text('boarding-seat')).toBe('Seat23A')
    expect(text('boarding-group')).toBe('GroupZONE 2')
    // The seat and group are at least twice the gate line's size: text-7xl (4.5rem) against text-2xl (1.5rem).
    expect(screen.getByTestId('boarding-gate').className).toContain('text-2xl')
    expect(screen.getByText('23A').className).toContain('text-7xl')
    expect(screen.getByText('ZONE 2').className).toContain('text-7xl')
    expect(screen.getAllByRole('button')).toHaveLength(1)
  })

  it.each([
    ['no seat or group', { gate: 'B41', flight: 'UA 924' }, ['Gate B41', 'UA 924', null, null]],
    ['a seat only', { gate: 'B41', flight: 'UA 924', seat: '23A' }, ['Gate B41', 'UA 924', 'Seat23A', null]],
    ['the chosen gate when the card has none', { chosen: 'Gate C3', flight: 'UA 924' }, ['Gate C3', 'UA 924', null, null]],
    ['no gate or flight', { group: '3' }, ['Gate —', '—', null, 'Group3']],
    ['nothing', {}, ['Gate —', '—', null, null]],
  ])('with %s, shows %j and no placeholders', (_, props, want) => {
    render(<BoardingView {...props} />)
    expect(['boarding-gate', 'boarding-flight', 'boarding-seat', 'boarding-group'].map(text)).toEqual(want)
    if (!want[2]) expect(screen.queryByText('Seat')).toBeNull()
    if (!want[3]) expect(screen.queryByText('Group')).toBeNull()
  })

  it('with cabin and seat 23C, shows the cabin outline with row 23, seat C marked under the seat', () => {
    render(<BoardingView gate="B41" flight="UA 924" seat="23C" group="3" cabin />)
    expect(text('boarding-seat')).toBe('Seat23C')
    const marked = screen.getAllByTestId('cabin-seat')
    expect(marked).toHaveLength(1)
    expect([marked[0].getAttribute('data-row'), marked[0].getAttribute('data-letter')]).toEqual(['23', 'C'])
    expect(text('cabin-caption')).toBe('Row 23 · Seat C')
    expect(screen.getAllByRole('button')).toHaveLength(1)
    expect(screen.getByRole('button', { name: 'Back' })).toBeTruthy()
  })

  it.each([
    ['no seat', { cabin: true }],
    ['a seat it cannot place', { cabin: true, seat: '23L' }],
    ['the cabin overview off', { cabin: false, seat: '23C' }],
    ['the cabin overview not given', { seat: '23C' }],
  ])('with %s, shows no cabin outline and nothing else changes', (_, props: { cabin?: boolean; seat?: string }) => {
    const { container } = render(<BoardingView gate="B41" flight="UA 924" group="3" {...props} />)
    expect(screen.queryByTestId('cabin-overview')).toBeNull()
    expect(container.querySelector('svg')).toBeNull()
    const shown = container.innerHTML
    cleanup()
    const plain = render(<BoardingView gate="B41" flight="UA 924" group="3" seat={props.seat} />)
    expect(plain.container.innerHTML).toBe(shown)
  })

  it.each([[undefined], ['23C'], ['41J']])('focuses Back on mount, and Enter goes back (cabin seat %j)', async (seat) => {
    const back = vi.spyOn(history, 'back').mockImplementation(() => {})
    const user = userEvent.setup()
    render(<BoardingView gate="B41" flight="UA 924" seat={seat ?? '23A'} group="3" cabin={seat !== undefined} />)
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Back' })))
    await user.keyboard('{Enter}')
    expect(back).toHaveBeenCalledTimes(1)
  })
})
