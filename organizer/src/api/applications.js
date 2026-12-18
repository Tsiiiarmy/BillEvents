import { api } from './client'

/** POST /applications → { ref, status, submittedAt, updatedAt } */
export const submitApplication = (draft) =>
  api('/applications', { method: 'POST', body: toApplicationRequest(draft) })

/** GET /applications/:ref → { ref, status, submittedAt, updatedAt } */
export const getApplicationStatus = (ref, opts) =>
  api(`/applications/${encodeURIComponent(ref)}`, opts)

// Turns the wizard's draft into the JSON the API expects.
// The ONLY place that knows both shapes. ⚠️ The `fayda` field names are GUESSES
// until you paste your draft; then we fix them here, nowhere else.
export function toApplicationRequest(d) {
  const f = d.fayda ?? {}
  return {
    eventKinds: d.eventKinds,
    otherKind: d.otherKind,
    eventSize: d.eventSize,
    email: d.email,
    phone: f.phone ?? '',
    organizerType: d.organizerType,
    orgName: d.orgName,
    merchantId: d.merchantId,
    city: d.city,
    answers: d.answers,
    agreedAccurate: d.agreeAccurate, // the draft calls it agreeAccurate; the API says agreedAccurate
    identity: {
      faydaSub: f.sub ?? '',
      fullName: f.fullName ?? f.name ?? '',
      idLast4: f.idLast4 ?? '',
      dateOfBirth: f.dateOfBirth ?? f.dob ?? '',
    },
  }
}