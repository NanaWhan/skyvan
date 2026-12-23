import React from 'react'

type P = { size?: number; className?: string }
const stroke = (size = 18, className?: string): React.SVGProps<SVGSVGElement> => ({
  width: size, height: size, viewBox: '0 0 24 24', fill: 'none',
  stroke: 'currentColor', strokeWidth: 1.6, strokeLinecap: 'round' as const,
  strokeLinejoin: 'round' as const, className, 'aria-hidden': true,
})

// Skyvan mark: the plane head-on. Small sizes use a simpler drawing.
const CARGO = '#ff7a1a'
export const SkyvanMark = ({ size = 24, className }: P) => {
  const cut = React.useId()
  if (size < 40) return (
    <svg width={size} height={size} viewBox="64 192 896 640" fill="currentColor" className={className} aria-hidden>
      <rect x="64" y="356" width="896" height="112" rx="40" />
      <rect x="256" y="192" width="128" height="200" rx="40" /><rect x="640" y="192" width="128" height="200" rx="40" />
      <path fillRule="evenodd" d="M256 440H768V728A104 104 0 0 1 664 832H360A104 104 0 0 1 256 728ZM336 528V656H472V528ZM552 528V656H688V528Z" />
    </svg>
  )
  return (
    <svg width={size} height={size} viewBox="92 236 840 552" fill="currentColor" className={className} aria-hidden>
      <mask id={cut} maskUnits="userSpaceOnUse" x="92" y="236" width="840" height="552">
        <rect x="92" y="236" width="840" height="552" fill="#fff" />
        <path fill="#000" d="M237.0 549.0L313.3 594.3A46 46 0 0 1 248.3 659.3L203.0 583.0L126.7 537.7A46 46 0 0 1 191.7 472.7Z" /><path fill="#000" d="M787.0 549.0L832.3 472.7A46 46 0 0 1 897.3 537.7L821.0 583.0L775.7 659.3A46 46 0 0 1 710.7 594.3Z" />
        <path fill="#000" d="M398 494H482L470 582H378ZM626 494H542L554 582H646Z" stroke="#000" strokeWidth="24" strokeLinejoin="round" />
      </mask>
      <g mask={`url(#${cut})`}>
        <rect x="92" y="388" width="840" height="76" rx="38" />
        <rect x="314" y="236" width="76" height="190" rx="38" /><rect x="634" y="236" width="76" height="190" rx="38" />
        <rect x="346" y="410" width="332" height="378" rx="76" />
        <rect x="194" y="440" width="52" height="80" /><rect x="778" y="440" width="52" height="80" />
        <circle cx="220" cy="566" r="72" /><circle cx="804" cy="566" r="72" />
      </g>
      <path d="M225.7 560.3L302.0 605.6A30 30 0 0 1 259.6 648.0L214.3 571.7L138.0 526.4A30 30 0 0 1 180.4 484.0Z" /><path d="M798.3 560.3L843.6 484.0A30 30 0 0 1 886.0 526.4L809.7 571.7L764.4 648.0A30 30 0 0 1 722.0 605.6Z" />
      <circle cx="220" cy="566" r="34" fill={CARGO} /><circle cx="804" cy="566" r="34" fill={CARGO} />
    </svg>
  )
}

// The same plane from the side, unloading a parcel. Flies across during a transfer.
export const SkyvanFlight = ({ className }: P) => (
  <svg viewBox="16 8 264 156" fill="currentColor" className={className} aria-hidden>
    <rect x="16" y="46" width="232" height="20" rx="10" />
    <path d="M40 50L25 19Q20 8 32 8H46Q53 8 56 14L76 50Z" />
    <path d="M92 50L79 25Q74 15 84 15H96Q102 15 105 21L120 50Z" />
    <path fillRule="evenodd" d="M44 62H226Q236 62 242 70L258 93Q280 99 280 122A24 24 0 0 1 256 146H112V90H56A12 12 0 0 1 44 78ZM206 77V97H238L226 80Q224 77 220 77ZM151.1 99.2L165.2 73.1A15 15 0 0 1 188.1 92.4L164.9 110.8L150.8 136.9A15 15 0 0 1 127.9 117.6ZM155.7 103.1L169.8 77.7A8.5 8.5 0 0 1 182.8 88.6L160.3 106.9L146.2 132.3A8.5 8.5 0 0 1 133.2 121.4Z" />
    <path d="M116 132L58 153Q52 156 54 161Q56 164 61 163L116 145Z" />
    <circle cx="158" cy="105" r="10" />
    <rect x="66" y="103" width="29" height="29" rx="5" transform="rotate(-20 80.5 117.5)" fill={CARGO} />
  </svg>
)

export const Gear = ({ size, className }: P) => (
  <svg {...stroke(size, className)}>
    <path d="M4 7h9M19 7h1M4 17h1M11 17h9" />
    <circle cx="16" cy="7" r="2.2" /><circle cx="8" cy="17" r="2.2" />
  </svg>
)
export const Monitor = ({ size, className }: P) => (
  <svg {...stroke(size, className)}><rect x="3" y="4.5" width="18" height="12" rx="1.5" /><path d="M2 20.5h20" /></svg>
)
export const Phone = ({ size, className }: P) => (
  <svg {...stroke(size, className)}><rect x="6" y="3" width="12" height="18" rx="2.5" /><path d="M11 18h2" /></svg>
)
export const FileGlyph = ({ size, className }: P) => (
  <svg {...stroke(size, className)}><path d="M14 3v5h5M14 3H6v18h12V8z" /></svg>
)
export const FolderGlyph = ({ size, className }: P) => (
  <svg {...stroke(size, className)}><path d="M3 6.5A1.5 1.5 0 0 1 4.5 5h4l2 2.5h7A1.5 1.5 0 0 1 19 9v8.5A1.5 1.5 0 0 1 17.5 19h-13A1.5 1.5 0 0 1 3 17.5z" /></svg>
)
export const ArrowDown = ({ size, className }: P) => (
  <svg {...stroke(size, className)} strokeWidth={1.8}><path d="M12 5v14M6 13l6 6 6-6" /></svg>
)
export const ArrowUp = ({ size, className }: P) => (
  <svg {...stroke(size, className)} strokeWidth={1.8}><path d="M12 19V5M6 11l6-6 6 6" /></svg>
)
export const Wifi = ({ size, className }: P) => (
  <svg {...stroke(size, className)}><path d="M5 12.5a10 10 0 0 1 14 0M8.5 16a5 5 0 0 1 7 0M2 9a15 15 0 0 1 20 0" /><circle cx="12" cy="19.5" r="1.1" fill="currentColor" stroke="none" /></svg>
)
export const WifiOff = ({ size, className }: P) => (
  <svg {...stroke(size, className)}><path d="M2 9a15 15 0 0 1 20 0M5 12.5a10 10 0 0 1 14 0M8.5 16a5 5 0 0 1 7 0" /><line x1="3" y1="3" x2="21" y2="21" /></svg>
)
export const Shield = ({ size, className }: P) => (
  <svg {...stroke(size, className)}><path d="M12 3l7 3v6c0 4-3 7-7 9-4-2-7-5-7-9V6z" /></svg>
)
export const AlertCircle = ({ size, className }: P) => (
  <svg {...stroke(size, className)} strokeWidth={1.7}><circle cx="12" cy="12" r="9" /><path d="M12 8v4.5M12 16h.01" /></svg>
)
export const Chevron = ({ size = 14, className }: P) => (
  <svg {...stroke(size, className)}><path d="M9 6l6 6-6 6" /></svg>
)
export const Link2 = ({ size, className }: P) => (
  <svg {...stroke(size, className)}><circle cx="8" cy="12" r="3.2" /><circle cx="16" cy="12" r="3.2" /><path d="M11 12h2" /></svg>
)
export const CheckShield = ({ size, className }: P) => (
  <svg {...stroke(size, className)}><path d="M12 3l7 3v6c0 4-3 7-7 9-4-2-7-5-7-9V6z" /><path d="M9 12l2 2 4-4" /></svg>
)
