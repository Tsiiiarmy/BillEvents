// ─── Organizer onboarding requirements ───
// The onboarding form is GENERATED from this file. When Compliance changes a rule,
// change it here (later: in the back office) and the form follows. No page code changes.

export const EVENT_KINDS = [
  'Concerts & music', 'Festivals', 'Comedy & shows', 'Conferences & talks',
  'Exhibitions & arts', 'Sports & outdoor', 'Food & drink', 'Community & religious', 'Other',
]

export const EVENT_SIZES = [
  { id: 'small', label: 'Up to 200 people' },
  { id: 'medium', label: '200 – 1,000' },
  { id: 'large', label: '1,000 – 5,000' },
  { id: 'xl', label: 'More than 5,000' },
]

// Every document that ANY organizer type might need, described once.
export const DOCS = {
  bank: { id: 'bank', title: 'Bank account proof', text: 'A cheque leaf or the first page of your bankbook, in the name you are registering with. Payouts go to this account.' },
  license: { id: 'license', title: 'Business licence', text: 'Your valid, renewed business (trade) licence.' },
  tinCert: { id: 'tinCert', title: 'TIN certificate', text: 'Your Taxpayer Identification Number certificate.' },
  vat: { id: 'vat', title: 'VAT registration certificate', text: 'Your VAT registration certificate.' },
  memorandum: { id: 'memorandum', title: 'Memorandum and Articles of Association', text: 'A certified copy.' },
  requestLetter: { id: 'requestLetter', title: 'Official request letter', text: 'On your letterhead, signed and stamped.' },
  csoLicence: { id: 'csoLicence', title: 'CSO operational licence', text: 'Your valid licence from the civil society authority.' },
  statute: { id: 'statute', title: 'Establishing regulation or statute', text: 'The regulation or statute that established your institution.' },
  headId: { id: 'headId', title: 'ID of the head or CEO', text: 'National ID of the person who leads the organization.' },
}

// need: 'required' = always asked · 'if' = a yes/no question first, upload only if "Yes"
const R = (doc) => ({ doc, need: 'required' })
const IF = (doc, ask) => ({ doc, need: 'if', ask })
const HEAD = IF('headId', 'Is the head of the organization someone other than you?')

export const ORGANIZER_TYPES = [
  {
    id: 'individual', title: 'Individual', icon: 'user',
    text: 'You organize events yourself, without a business licence.',
    note: 'Lighter tier with limits on event size and sales. Pending BillPay Compliance approval.',
    docs: [R('bank')],
  },
  {
    id: 'business', title: 'Licensed business', icon: 'star', kyc: 1,
    text: 'Sole proprietor, promoter or event organizer with a licence.',
    orgName: 'Business name',
    docs: [R('license'), R('tinCert'), IF('vat', 'Are you VAT registered?'), R('bank')],
  },
  {
    id: 'company', title: 'Company', icon: 'building', kyc: 2,
    text: 'PLC, share company, event agency or corporate.',
    orgName: 'Company name',
    docs: [R('license'), R('tinCert'), R('vat'), R('memorandum'), HEAD, R('bank')],
  },
  {
    id: 'ngo', title: 'NGO, charity or association', icon: 'heart', kyc: 4,
    text: 'Fundraisers, awareness and community events.',
    orgName: 'Organization name',
    docs: [R('requestLetter'), R('csoLicence'), IF('tinCert', 'Do you have a TIN?'), IF('vat', 'Are you VAT registered?'), HEAD, R('bank')],
  },
  {
    id: 'government', title: 'Government body', icon: 'flag', kyc: 3,
    text: 'Public institution or public enterprise.',
    orgName: 'Institution name',
    docs: [R('requestLetter'), R('statute'), IF('license', 'Do you have a business licence?'), IF('tinCert', 'Do you have a TIN?'), IF('vat', 'Are you VAT registered?'), HEAD, R('bank')],
  },
  {
    id: 'merchant', title: 'Existing BillPay merchant', icon: 'wallet',
    text: 'Hotels, restaurants and venues already on BillPay.',
    note: 'Fast-track: we link your verified BillPay account, so no documents to upload.',
    orgName: 'Business name', merchantId: true,
    docs: [],
  },
  // Kept in the config but hidden in version 1 (KYC categories 5 and 6).
  { id: 'financial', title: 'Financial institution', icon: 'bank', kyc: 5, enabled: false, docs: [] },
  { id: 'gaming', title: 'Gaming company', icon: 'star', kyc: 6, enabled: false, docs: [] },
]

export const ENABLED_TYPES = ORGANIZER_TYPES.filter((t) => t.enabled !== false)
export const typeById = (id) => ORGANIZER_TYPES.find((t) => t.id === id)

/** The yes/no questions for this type. */
export const questionsFor = (typeId) => typeById(typeId)?.docs.filter((r) => r.need === 'if') ?? []

/** The documents this applicant must upload, after their yes/no answers. */
export function docsFor(typeId, answers = {}) {
  const type = typeById(typeId)
  if (!type) return []
  return type.docs
    .filter((r) => r.need === 'required' || answers[r.doc] === true)
    .map((r) => ({ ...DOCS[r.doc], required: true }))
}

// ─── Agreement ───
export const AGREEMENT_URL = '/docs/billevents-organizer-agreement.pdf'
export const AGREEMENT_DOC = {
  id: 'agreement',
  title: 'Signed organizer agreement',
  text: 'Every page signed. Organizations also stamp it.',
  required: true,
}