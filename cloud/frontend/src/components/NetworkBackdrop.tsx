/**
 * NetworkBackdrop — the muted drawing behind the public pages.
 *
 * This is deliberately a *technical elevation*, not an illustration: building
 * massing in hairline outline, a horizontal trunk with drops into each roof,
 * and sparse field-device markers inside the envelopes. The read we want is a
 * BAS riser diagram left on a desk, so the vocabulary is drafting — hairlines,
 * a dot grid, a single accent — rather than lit windows and rooftop beacons.
 *
 * Drawn against the dark ground (st.bg), so the linework uses the bright stops:
 * the brand teal #0B6E7F is only ~3:1 here and would read as mud.
 *
 * Motion is limited to two slow dash flows along the trunk and a couple of
 * breathing nodes. Everything uses CSS animation so prefers-reduced-motion
 * turns it off (see .st-flow / .st-breathe in index.css).
 */

type Bldg = { x: number; w: number; h: number }

const GROUND = 470
const TRUNK_Y = 92

const BLDGS: Bldg[] = [
  { x: 40, w: 110, h: 150 },
  { x: 186, w: 84, h: 232 },
  { x: 306, w: 132, h: 188 },
  { x: 474, w: 96, h: 288 },
  { x: 606, w: 120, h: 172 },
  { x: 762, w: 88, h: 244 },
  { x: 886, w: 140, h: 196 },
  { x: 1062, w: 98, h: 158 },
]

/** The node where the trunk drop lands — centred on each roof. */
const ROOFS = BLDGS.map(b => ({ x: Math.round(b.x + b.w / 2), y: GROUND - b.h }))

/** The one building that carries the accent. Tallest, so it anchors the eye. */
const ACCENT = 3

const TRUNK_X0 = ROOFS[0].x
const TRUNK_X1 = ROOFS[ROOFS.length - 1].x

/** Floor lines — suggests storeys without drawing a single lit window. */
function floorsFor(b: Bldg): number[] {
  const out: number[] = []
  for (let y = GROUND - 28; y > GROUND - b.h + 16; y -= 28) out.push(y)
  return out
}

/** Sparse, deterministic field-device markers inside each envelope. */
function devicesFor(b: Bldg, i: number): { x: number; y: number }[] {
  const cols = Math.max(1, Math.floor((b.w - 24) / 34))
  const rows = Math.max(1, Math.floor((b.h - 56) / 46))
  const out: { x: number; y: number }[] = []
  for (let r = 0; r < rows; r++) {
    for (let c = 0; c < cols; c++) {
      if ((r * 5 + c * 3 + i * 7) % 3 !== 0) continue
      out.push({ x: b.x + 16 + c * 34, y: GROUND - b.h + 40 + r * 46 })
    }
  }
  return out
}

const LIGHT = '#EDF0F1'
const TEAL = '#38A7BC'
const AMBER = '#E68A2B'

export default function NetworkBackdrop({
  className = '',
  fade = false,
}: {
  className?: string
  fade?: boolean
}) {
  return (
    <div className={`pointer-events-none absolute inset-0 overflow-hidden ${className}`} aria-hidden="true">
      <svg
        viewBox={`0 0 1200 ${GROUND + 90}`}
        className="h-full w-full select-none"
        preserveAspectRatio="xMidYMax slice"
        role="presentation"
      >
        <defs>
          <pattern id="st-grid" width="32" height="32" patternUnits="userSpaceOnUse">
            <circle cx="1" cy="1" r="1" fill={LIGHT} fillOpacity="0.05" />
          </pattern>
          <linearGradient id="st-ground" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={LIGHT} stopOpacity="0" />
            <stop offset="100%" stopColor={LIGHT} stopOpacity="0.04" />
          </linearGradient>
        </defs>

        <rect width="1200" height={GROUND + 90} fill="url(#st-grid)" />
        <rect y={GROUND - 200} width="1200" height={290} fill="url(#st-ground)" />

        {/* Trunk: the horizontal bus every site hangs off */}
        <g stroke={TEAL} fill="none">
          <line x1={TRUNK_X0} y1={TRUNK_Y} x2={TRUNK_X1} y2={TRUNK_Y} strokeOpacity="0.2" strokeWidth="1" />
          <line
            x1={TRUNK_X0}
            y1={TRUNK_Y}
            x2={TRUNK_X1}
            y2={TRUNK_Y}
            strokeOpacity="0.55"
            strokeWidth="1.25"
            strokeDasharray="3 15"
            className="st-flow"
          />
          {ROOFS.map((p, i) => (
            <line key={i} x1={p.x} y1={TRUNK_Y} x2={p.x} y2={p.y} strokeOpacity="0.16" strokeWidth="1" />
          ))}
          {/* Two drops carry visible traffic — enough to read as live, not busy */}
          <line
            x1={ROOFS[ACCENT].x}
            y1={TRUNK_Y}
            x2={ROOFS[ACCENT].x}
            y2={ROOFS[ACCENT].y}
            strokeOpacity="0.5"
            strokeWidth="1.25"
            strokeDasharray="3 15"
            className="st-flow-slow"
          />
          <line
            x1={ROOFS[6].x}
            y1={TRUNK_Y}
            x2={ROOFS[6].x}
            y2={ROOFS[6].y}
            strokeOpacity="0.38"
            strokeWidth="1.25"
            strokeDasharray="3 15"
            className="st-flow"
          />
        </g>

        {/* Trunk terminations */}
        <g fill="none" stroke={TEAL} strokeOpacity="0.3">
          <line x1={TRUNK_X0} y1={TRUNK_Y - 6} x2={TRUNK_X0} y2={TRUNK_Y + 6} />
          <line x1={TRUNK_X1} y1={TRUNK_Y - 6} x2={TRUNK_X1} y2={TRUNK_Y + 6} />
        </g>

        {/* Building envelopes */}
        {BLDGS.map((b, i) => {
          const top = GROUND - b.h
          return (
            <g key={i}>
              <rect x={b.x} y={top} width={b.w} height={b.h} fill={LIGHT} fillOpacity="0.022" />
              <rect
                x={b.x}
                y={top}
                width={b.w}
                height={b.h}
                fill="none"
                stroke={TEAL}
                strokeOpacity="0.26"
                strokeWidth="1"
              />
              {/* Parapet */}
              <line
                x1={b.x - 4}
                y1={top}
                x2={b.x + b.w + 4}
                y2={top}
                stroke={TEAL}
                strokeOpacity="0.4"
                strokeWidth="1.25"
              />
              {floorsFor(b).map(y => (
                <line
                  key={y}
                  x1={b.x}
                  y1={y}
                  x2={b.x + b.w}
                  y2={y}
                  stroke={TEAL}
                  strokeOpacity="0.1"
                  strokeWidth="1"
                />
              ))}
              {devicesFor(b, i).map((d, k) => (
                <rect
                  key={k}
                  x={d.x}
                  y={d.y}
                  width="3.5"
                  height="3.5"
                  fill={i === ACCENT && k === 1 ? AMBER : TEAL}
                  fillOpacity={i === ACCENT && k === 1 ? 0.85 : 0.32}
                />
              ))}
            </g>
          )
        })}

        {/* Roof nodes — the supervisor at each site */}
        {ROOFS.map((p, i) => {
          const accent = i === ACCENT
          return (
            <g key={i}>
              {accent && (
                <circle
                  cx={p.x}
                  cy={p.y}
                  r="9"
                  fill="none"
                  stroke={AMBER}
                  strokeWidth="1"
                  opacity="0.35"
                  className="st-breathe"
                />
              )}
              {i === 6 && (
                <circle
                  cx={p.x}
                  cy={p.y}
                  r="8"
                  fill="none"
                  stroke={TEAL}
                  strokeWidth="1"
                  opacity="0.28"
                  className="st-breathe-late"
                />
              )}
              <rect
                x={p.x - 3.5}
                y={p.y - 3.5}
                width="7"
                height="7"
                fill={accent ? AMBER : TEAL}
                fillOpacity={accent ? 0.9 : 0.5}
              />
            </g>
          )
        })}

        {/* Grade */}
        <line x1="0" y1={GROUND} x2="1200" y2={GROUND} stroke={LIGHT} strokeOpacity="0.12" strokeWidth="1" />
      </svg>

      {fade && (
        <div className="absolute inset-x-0 bottom-0 h-40 bg-gradient-to-b from-transparent to-st-bg" />
      )}
    </div>
  )
}
