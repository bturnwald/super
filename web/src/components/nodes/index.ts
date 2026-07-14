import type { NodeTypes } from '@xyflow/react'
import SheetNode from './SheetNode'

// React Flow requires nodeTypes to be a stable reference (defined outside render).
// All backend node types map to the same generic SheetNode component.
export const nodeTypes: NodeTypes = {
  add: SheetNode,
  subtract: SheetNode,
  multiply: SheetNode,
  divide: SheetNode,
  clamp: SheetNode,
  abs: SheetNode,
  negate: SheetNode,
  and: SheetNode,
  or: SheetNode,
  not: SheetNode,
  compare: SheetNode,
  switch: SheetNode,
  point_read: SheetNode,
  point_write: SheetNode,
  point: SheetNode,
  sine_wave: SheetNode,
  bool_toggle: SheetNode,
}
