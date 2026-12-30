import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  boardingStarts,
  boardingVerdict,
  checkInCloses,
  clearTrip,
  departureAt,
  loadTrip,
  parseCode,
  parseDeparture,
  parseFlight,
  parseGate,
  parseGroup,
  parseSeat,
  saveTrip,
  timeLeft,
  useNow,
} from './trip'
import { act, renderHook } from '@testing-library/preact'
import { clock, countdown } from './format'

const at = (hhmm: string, day = 29) => {
  const [h, m] = hhmm.split(':').map(Number)
  return new Date(2026, 11, day, h, m)
}

describe('trip times', () => {
  it('closes check-in 60 min and starts boarding 40 min before a 14:30 departure', () => {
    const dep = departureAt(at('12:25'), '14:30')
    expect(clock(checkInCloses(dep))).toBe('13:30')
    expect(clock(boardingStarts(dep))).toBe('13:50')
    expect(countdown(timeLeft(at('12:25'), checkInCloses(dep)), 'closed')).toBe('in 1 h 5 min')
    expect(countdown(timeLeft(at('12:25'), boardingStarts(dep)), 'started')).toBe('in 1 h 25 min')
  })

  it('says closed and started once those times have passed', () => {
    const now = at('14:00')
    const dep = departureAt(now, '14:30')
    expect(countdown(timeLeft(now, checkInCloses(dep)), 'closed')).toBe('closed')
    expect(countdown(timeLeft(now, boardingStarts(dep)), 'started')).toBe('started')
  })

  it('takes a departure that has passed today as tomorrow', () => {
    expect(departureAt(at('15:00'), '14:30').getDate()).toBe(30)
    expect(departureAt(at('14:00'), '14:30').getDate()).toBe(29)
  })

  it.each([
    [5, 'in 5 min'],
    [60, 'in 1 h'],
    [65, 'in 1 h 5 min'],
  ])('countdown(%s) is %s', (left, want) => {
    expect(countdown(left, 'closed')).toBe(want)
  })

  it.each([
    ['13:30', 6, 'You reach the gate about 14 min before boarding'],
    ['13:45', 6, 'Boarding starts before you arrive'],
    ['13:55', 6, 'Boarding has started'],
    ['13:30', undefined, null],
  ])('at %s with a %s min walk the verdict is %s', (now, mins, want) => {
    expect(boardingVerdict(at(now), '14:30', mins)).toBe(want)
  })
})

describe('trip input', () => {
  it.each([
    ['ab12cd', 'AB12CD'],
    [' XY9Z8W ', 'XY9Z8W'],
    ['ab12c', null],
    ['ab12cde', null],
    ['ab-2cd', null],
  ])('parseCode(%j) is %s', (typed, want) => {
    expect(parseCode(typed)).toBe(want)
  })

  it.each([
    [' ua 924 ', 'UA 924'],
    ['ua   924', 'UA 924'],
    ['BA0293', 'BA0293'],
    ['UA 92412', 'UA 92412'],
    ['UA 924123', null],
    ['UA-924', null],
    ['', null],
  ])('parseFlight(%j) is %s', (typed, want) => {
    expect(parseFlight(typed)).toBe(want)
  })

  it.each([
    ['b41', 'B41'],
    [' d20 ', 'D20'],
    ['A1', 'A1'],
    ['B141', 'B141'],
    ['B1411', null],
    ['B-41', null],
    ['', null],
  ])('parseGate(%j) is %s', (typed, want) => {
    expect(parseGate(typed)).toBe(want)
  })

  it.each([
    ['23a', '23A'],
    [' 1C ', '1C'],
    ['123F', '123F'],
    ['1234F', null],
    ['A23', null],
    ['23', null],
    ['23AB', null],
    ['', null],
  ])('parseSeat(%j) is %s', (typed, want) => {
    expect(parseSeat(typed)).toBe(want)
  })

  it.each([
    ['3', '3'],
    ['b', 'B'],
    ['zone  2', 'ZONE 2'],
    ['pre', 'PRE'],
    ['GROUP 12', 'GROUP 12'],
    ['GROUP 123', null],
    ['Zone-2', null],
    ['', null],
  ])('parseGroup(%j) is %s', (typed, want) => {
    expect(parseGroup(typed)).toBe(want)
  })

  it.each([
    ['14:30', '14:30'],
    ['1430', '14:30'],
    ['9:05', '09:05'],
    ['24:00', null],
    ['14:60', null],
    ['soon', null],
  ])('parseDeparture(%j) is %s', (typed, want) => {
    expect(parseDeparture(typed)).toBe(want)
  })
})

describe('useNow', () => {
  afterEach(() => vi.useRealTimers())

  it('moves on at the start of each minute', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 11, 29, 12, 25, 40))
    const { result, unmount } = renderHook(() => useNow())
    expect(clock(result.current)).toBe('12:25')
    act(() => {
      vi.advanceTimersByTime(21_000)
    })
    expect(clock(result.current)).toBe('12:26')
    act(() => {
      vi.advanceTimersByTime(60_000)
    })
    expect(clock(result.current)).toBe('12:27')
    unmount()
  })
})

describe('trip storage', () => {
  beforeEach(() => clearTrip())
  afterEach(() => {
    vi.restoreAllMocks()
    clearTrip()
  })

  it('keeps the trip in localStorage and clears it', () => {
    const trip = { departure: '14:30', code: 'AB12CD', flight: 'UA 924' }
    saveTrip(trip)
    expect(JSON.parse(localStorage.getItem('travelGoggles.trip')!)).toEqual(trip)
    expect(loadTrip()).toEqual(trip)
    clearTrip()
    expect(localStorage.getItem('travelGoggles.trip')).toBeNull()
    expect(loadTrip()).toBeNull()
  })

  it('loads a trip saved before the flight field with the flight empty', () => {
    localStorage.setItem('travelGoggles.trip', JSON.stringify({ departure: '14:30', code: 'AB12CD' }))
    expect(loadTrip()).toEqual({ departure: '14:30', code: 'AB12CD', flight: '' })
  })

  it('keeps the gate, and loads a trip saved before the gate field without one', () => {
    const trip = { departure: '14:30', code: 'AB12CD', flight: 'UA 924', gate: 'B41' }
    saveTrip(trip)
    expect(loadTrip()).toEqual(trip)
    localStorage.setItem('travelGoggles.trip', JSON.stringify({ departure: '14:30', code: 'AB12CD', flight: 'UA 924' }))
    expect(loadTrip()).toEqual({ departure: '14:30', code: 'AB12CD', flight: 'UA 924' })
    expect(loadTrip()?.gate).toBeUndefined()
  })

  it('keeps the seat and group, and loads a trip saved before them without either', () => {
    const trip = { departure: '14:30', code: 'AB12CD', flight: 'UA 924', seat: '23A', group: 'ZONE 2' }
    saveTrip(trip)
    expect(loadTrip()).toEqual(trip)
    localStorage.setItem('travelGoggles.trip', JSON.stringify({ departure: '14:30', code: 'AB12CD', flight: 'UA 924' }))
    expect(loadTrip()).toEqual({ departure: '14:30', code: 'AB12CD', flight: 'UA 924' })
    expect(loadTrip()?.seat).toBeUndefined()
    expect(loadTrip()?.group).toBeUndefined()
  })

  it('falls back to memory for the session when storage is blocked', () => {
    const blocked = () => {
      throw new DOMException('blocked', 'SecurityError')
    }
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(blocked)
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked)
    vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(blocked)
    saveTrip({ departure: '14:30', code: 'AB12CD', flight: '' })
    expect(loadTrip()).toEqual({ departure: '14:30', code: 'AB12CD', flight: '' })
    clearTrip()
    expect(loadTrip()).toBeNull()
  })
})
