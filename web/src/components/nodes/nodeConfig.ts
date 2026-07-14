export interface SlotDefs {
  inputs: string[]
  outputs: string[]
}

export interface NodeCategory {
  label: string
  headerBg: string   // tailwind bg class
  headerText: string // tailwind text class
}

export const NODE_SLOTS: Record<string, SlotDefs> = {
  // Math
  add:      { inputs: ['in_a', 'in_b'], outputs: ['out'] },
  subtract: { inputs: ['in_a', 'in_b'], outputs: ['out'] },
  multiply: { inputs: ['in_a', 'in_b'], outputs: ['out'] },
  divide:   { inputs: ['in_a', 'in_b'], outputs: ['out'] },
  clamp:    { inputs: ['in', 'min', 'max'], outputs: ['out'] },
  abs:      { inputs: ['in'], outputs: ['out'] },
  negate:   { inputs: ['in'], outputs: ['out'] },
  // Logic
  and:      { inputs: ['in_a', 'in_b'], outputs: ['out'] },
  or:       { inputs: ['in_a', 'in_b'], outputs: ['out'] },
  not:      { inputs: ['in'], outputs: ['out'] },
  compare:  { inputs: ['in_a', 'in_b'], outputs: ['out'] },
  switch:   { inputs: ['condition', 'if_true', 'if_false'], outputs: ['out'] },
  // I/O
  point_read:  { inputs: [], outputs: ['out'] },
  point_write: { inputs: ['in'], outputs: [] },
  // Point (global setpoint)
  point: { inputs: ['in'], outputs: ['out'] },
  // Generators
  sine_wave:   { inputs: [], outputs: ['out'] },
  bool_toggle: { inputs: [], outputs: ['out'] },
}

const MATH = { label: 'math', headerBg: 'bg-sky-600', headerText: 'text-white' }
const LOGIC = { label: 'logic', headerBg: 'bg-violet-600', headerText: 'text-white' }
const IO = { label: 'i/o', headerBg: 'bg-emerald-600', headerText: 'text-white' }
const GEN = { label: 'gen', headerBg: 'bg-orange-500', headerText: 'text-white' }
const POINT = { label: 'point', headerBg: 'bg-indigo-600', headerText: 'text-white' }
const UNKNOWN = { label: '?', headerBg: 'bg-gray-500', headerText: 'text-white' }

export const NODE_CATEGORY: Record<string, NodeCategory> = {
  add: MATH, subtract: MATH, multiply: MATH, divide: MATH,
  clamp: MATH, abs: MATH, negate: MATH,
  and: LOGIC, or: LOGIC, not: LOGIC, compare: LOGIC, switch: LOGIC,
  point_read: IO, point_write: IO,
  sine_wave: GEN, bool_toggle: GEN,
  point: POINT,
}

// Nodes whose card shows a config summary row below the header.
const HAS_CONFIG_ROW = new Set(['point_read', 'point_write', 'point'])

export function getSlots(type: string): SlotDefs {
  return NODE_SLOTS[type] ?? { inputs: ['in'], outputs: ['out'] }
}

export function getCategory(type: string): NodeCategory {
  return NODE_CATEGORY[type] ?? UNKNOWN
}

// Pixel constants — must match SheetNode layout exactly for handle alignment.
export const HEADER_H = 34
export const CONFIG_H = 26  // shown only for point_read / point_write
export const SLOT_H = 26
export const PAD_V = 6
export const NODE_W = 220

export function hasConfigRow(type: string): boolean {
  return HAS_CONFIG_ROW.has(type)
}

export function nodeHeight(type: string): number {
  const { inputs, outputs } = getSlots(type)
  const rows = Math.max(inputs.length, outputs.length, 1)
  return HEADER_H + (hasConfigRow(type) ? CONFIG_H : 0) + PAD_V * 2 + rows * SLOT_H
}

export function handleTop(slotIndex: number, type: string): number {
  return HEADER_H + (hasConfigRow(type) ? CONFIG_H : 0) + PAD_V + slotIndex * SLOT_H + SLOT_H / 2
}
