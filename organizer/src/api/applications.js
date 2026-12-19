import { api } from './client'

/** POST /applications → { ref, status, submittedAt, updatedAt } */
export const submitApplication = (draft) =>
  api('/applications', { method: 'POST', body: toApplicationRequest(draft) })

/** GET /applications/:ref → { ref, status, submittedAt, updatedAt } */
export const getApplicationStatus = (ref, opts) =>
  api(`/applications/${encodeURIComponent(ref)}`, opts)

// "Concerts & music" → "concerts_music". Labels are for people; ids are for storage.
export const toId = (label) =>
  String(label).toLowerCase().trim().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '')

const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/

// Translates the wizard's draft into the JSON the API expects.
// This is the ONLY place that knows both shapes.
export function toApplicationRequest(d) {
  const f = d.fayda ?? {}
  const dob = f.dateOfBirth ?? f.dob ?? ''
  return {
    eventKinds: (d.eventKinds ?? []).map(toId),
    otherKind: d.otherKind,
    eventSize: d.eventSize,
    email: d.email,
    phone: f.phone ?? '',
    organizerType: d.organizerType,
    orgName: d.orgName,
    merchantId: d.merchantId,
    city: d.city,
    answers: d.answers,
    agreedAccurate: d.agreeAccurate, // the draft says agreeAccurate; the API says agreedAccurate
    // TEMPORARY dev identity. When real Fayda is connected, the SERVER fills this
    // from its own verified session and this whole block is deleted.
    identity: {
      faydaSub: f.sub ?? `dev-${f.last4 ?? '0000'}`, // the mock Fayda has no stable ID yet
      fullName: f.fullName ?? '',
      idLast4: f.last4 ?? '',
      dateOfBirth: ISO_DATE.test(dob) ? dob : '', // only send a clean YYYY-MM-DD
    },
  }
}