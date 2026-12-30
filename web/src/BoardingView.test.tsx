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

  it('focuses Back on mount, and Enter goes back', async () => {
    const back = vi.spyOn(history, 'back').mockImplementation(() => {})
    const user = userEvent.setup()
    render(<BoardingView gate="B41" flight="UA 924" seat="23A" group="3" />)
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Back' })))
    await user.keyboard('{Enter}')
    expect(back).toHaveBeenCalledTimes(1)
  })
})
