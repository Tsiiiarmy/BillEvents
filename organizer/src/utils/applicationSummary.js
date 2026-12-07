import { EVENT_SIZES, typeById, docsFor, AGREEMENT_DOC } from '../data/organizerTypes'

// rows are [label, value, ok]. ok: true = ✓, false = problem, undefined = plain
export function buildApplicationSummary(d, docs) {
  const type = typeById(d.organizerType)
  const kinds = (d.eventKinds ?? []).map((k) =>
    k === 'Other' && d.otherKind?.trim() ? `Other (${d.otherKind.trim()})` : k,
  )
  const size = EVENT_SIZES.find((s) => s.id === d.eventSize)?.label
  const id = d.fayda
  const docRow = (doc) =>
    docs?.[doc.id] ? [doc.title, docs[doc.id].name, true] : [doc.title, 'Not uploaded', false]

  return [
    {
      step: 0,
      title: 'Your events',
      rows: [
        ['Event types', kinds.join(', ') || '—'],
        ['Typical size', size || '—'],
      ],
    },
    {
      step: 1,
      title: 'Identity',
      rows: [
        ...(id?.verified
          ? [
              ['National ID', `Verified with Fayda (•••• ${id.last4})`, true],
              ['Name', id.fullName],
              ['Phone', id.phone],
            ]
          : [['National ID', 'Not verified', false]]),
        ['Email', d.email?.trim() || '—'],
      ],
    },
    {
      step: 2,
      title: 'Organizer',
      rows: [
        ['Organizer type', type?.title ?? 'Not chosen', type ? undefined : false],
        ...(type?.orgName ? [[type.orgName, d.orgName?.trim() || '—']] : []),
        ...(type?.merchantId ? [['BillPay merchant ID', d.merchantId?.trim() || '—']] : []),
        ['City', d.city || '—'],
        ...docsFor(d.organizerType, d.answers ?? {}).map(docRow),
      ],
    },
    {
      step: 3,
      title: 'Agreement',
      rows: [
        docRow(AGREEMENT_DOC),
        ['Information is accurate', d.agreeAccurate ? 'Confirmed' : 'Not confirmed', d.agreeAccurate],
      ],
    },
  ]
}

// Keeps just the file details (not the file) so an application can be shown and edited later
export const docsMeta = (docs) =>
  Object.fromEntries(
    Object.entries(docs).map(([k, f]) => [
      k,
      { name: f.name, size: f.size, type: f.type, previewUrl: null, status: 'done', progress: 100 },
    ]),
  )