// The server counts money in santim (100 santim = 1 birr). Screens show birr.

/** 168000 → "1,680"   26250 → "262.50". Cents appear only when there are any. */
export function birr(santim) {
  const n = (santim ?? 0) / 100
  const whole = Number.isInteger(n)
  return n.toLocaleString('en-US', { minimumFractionDigits: whole ? 0 : 2, maximumFractionDigits: 2 })
}

/** 168000 → "1,680 ETB" */
export const etb = (santim) => `${birr(santim)} ETB`