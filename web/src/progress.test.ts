import { describe, expect, it } from 'vitest'
import type { components } from './api/schema'
import { metres, progress, type Fix } from './progress'

type Turn = components['schemas']['Turn']

// A metre north is about 1 / 111,195 of a degree.
const M = 1 / 111195

// Three turns on a line north: a left at 100 m, a right at 200 m, the gate at 300 m.
const turn = (direction: Turn['direction'], north: number): Turn => ({
  direction,
  at: [0, north],
  feet: 328,
  metres: 100,
  step: direction,
  lat: 38.95 + north * M,
  lon: -77.45,
})
const turns = [turn('left', 100), turn('right', 200), turn('arrive', 300)]
const at = (north: number, accuracy = 10): Fix => ({ lat: 38.95 + north * M, lon: -77.45, accuracy })

describe('progress', () => {
  it('measures metres between two points', () => {
    expect(metres(at(0), at(100))).toBeCloseTo(100, 0)
  })

  it('counts the feet down as the traveler walks toward the turn', () => {
    const a = progress(turns, 0, at(0))
    const b = progress(turns, 0, at(40))
    expect(a.index).toBe(0)
    expect(b.index).toBe(0)
    expect(a.feet).toBeCloseTo(328, 0)
    expect(b.feet).toBeCloseTo(197, 0)
  })

  it.each([
    ['within 15 m', 86, 1],
    ['just outside 15 m', 80, 0],
    ['past the turn', 130, 1],
    ['past two turns', 240, 2],
  ])('moves on %s', (_, north, want) => {
    expect(progress(turns, 0, at(north)).index).toBe(want)
  })

  it('stays on the arrival when reached and shows the feet to the gate', () => {
    const p = progress(turns, 2, at(300))
    expect(p.index).toBe(2)
    expect(p.feet).toBeCloseTo(0, 0)
  })

  it('never moves back', () => {
    expect(progress(turns, 1, at(0))).toEqual({ index: 1, feet: expect.closeTo(656, 0) as number, arrived: false })
  })

  it.each([
    ['at the gate', 2, 300, true],
    ['15 m short of the gate', 2, 285, true],
    ['16 m short of the gate', 2, 284, false],
    ['15 m past the gate', 2, 315, true],
    ['within 15 m of an earlier turn', 0, 100, false],
    ['reaching the gate from an earlier turn', 0, 300, true],
  ])('arrived %s is %s', (_, index, north, want) => {
    expect(progress(turns, index, at(north)).arrived).toBe(want)
  })

  it.each([
    ['no fix', null],
    ['a fix less accurate than 50 m', at(95, 60)],
    ['a fix without accuracy', at(95, Number.NaN)],
  ])('changes nothing with %s', (_, fix) => {
    expect(progress(turns, 0, fix)).toEqual({ index: 0, feet: null, arrived: false })
  })

  it('changes nothing when the turns have no real-world position', () => {
    const plain = turns.map((t) => ({ ...t, lat: undefined, lon: undefined }))
    expect(progress(plain, 0, at(95))).toEqual({ index: 0, feet: null, arrived: false })
    expect(progress(plain, 2, at(300)).arrived).toBe(false)
  })
})
