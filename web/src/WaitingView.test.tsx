import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/preact'
import userEvent from '@testing-library/user-event'
import { WaitingView } from './WaitingView'

describe('WaitingView', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date(2026, 11, 29, 12, 25))
  })
  afterEach(() => {
    cleanup()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  const lines = () => [screen.getByTestId('waiting-gate').textContent, screen.getByTestId('waiting-boarding').textContent]

  it.each([
    ['the card gate and departure', { gate: 'B41', departure: '14:30' }, ['Gate B41', 'Boarding starts 13:50']],
    ['the card gate over the chosen gate', { gate: 'C3', chosen: 'Gate B41' }, ['Gate C3', 'Boarding starts —']],
    ['the chosen gate when the card has none', { chosen: 'Gate B41', departure: '09:05' }, ['Gate B41', 'Boarding starts 08:25']],
    ['neither gate nor departure', {}, ['Gate —', 'Boarding starts —']],
  ])('with %s, shows only two lines: %j', (_, props, want) => {
    render(<WaitingView {...props} />)
    expect(lines()).toEqual(want)
    // The one control is the whole screen; nothing else is visible.
    expect(screen.getAllByRole('button')).toHaveLength(1)
    expect(screen.getByRole('button', { name: 'Back' }).textContent).toBe(want.join(''))
  })

  it('focuses Back on mount, and Enter goes back', async () => {
    const back = vi.spyOn(history, 'back').mockImplementation(() => {})
    const user = userEvent.setup()
    render(<WaitingView gate="B41" />)
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Back' })))
    await user.keyboard('{Enter}')
    expect(back).toHaveBeenCalledTimes(1)
  })
})
