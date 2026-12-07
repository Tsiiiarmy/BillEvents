import { Icon } from '../common/Icon'
import { DocumentUpload } from './DocumentUpload'
import { AGREEMENT_URL, AGREEMENT_DOC } from '../../data/organizerTypes'

const ERR = 'mt-2 text-xs font-medium text-red-600 dark:text-red-400'

const HOW = [
  ['download', 'Download', 'Get the BillEvents organizer agreement (PDF).'],
  ['file', 'Sign', 'Sign every page. Organizations also stamp it.'],
  ['upload', 'Upload', 'Upload a clear scan or photo below.'],
]

export function validateSignAgreement(d, { docs }) {
  const x = {}
  const f = docs.agreement
  if (!f) x.agreement = 'Upload the signed agreement.'
  else if (f.status === 'uploading') x.agreement = 'Please wait for this upload to finish.'
  if (!d.agreeAccurate) x.agreeAccurate = 'Please confirm this to continue.'
  return x
}

export function SignAgreementStep({ data, set, errors, uploads, clearError }) {
  return (
    <div className="grid gap-8">
      <ol className="grid gap-4 sm:grid-cols-3">
        {HOW.map(([icon, title, text], i) => (
          <li key={title} className="rounded-2xl bg-mist p-4 dark:bg-navy">
            <span className="text-xs font-bold tracking-[0.2em] text-teal dark:text-aqua">0{i + 1}</span>
            <p className="mt-1 flex items-center gap-2 font-heading font-bold">
              <Icon n={icon} className="h-4 w-4" /> {title}
            </p>
            <p className="mt-1 text-sm text-mortar dark:text-white/70">{text}</p>
          </li>
        ))}
      </ol>

      <a href={AGREEMENT_URL} download
        className="inline-flex w-fit items-center gap-2 rounded-full bg-navy px-5 py-2.5 text-sm font-bold text-white hover:bg-navy/90 focus-visible:outline-2 focus-visible:outline-offset-2 dark:bg-white dark:text-navy">
        <Icon n="download" className="h-4 w-4" /> Download agreement (PDF)
      </a>

      <DocumentUpload doc={AGREEMENT_DOC} file={uploads.docs.agreement}
        error={errors.agreement || uploads.errors.agreement}
        onSelect={(f) => { clearError('agreement'); uploads.add('agreement', f) }}
        onRemove={() => uploads.remove('agreement')} />

      <div>
        <label className="flex cursor-pointer items-start gap-3 text-sm">
          <input type="checkbox" checked={data.agreeAccurate}
            onChange={(e) => set('agreeAccurate')(e.target.checked)}
            aria-invalid={!!errors.agreeAccurate || undefined}
            className="mt-0.5 h-5 w-5 shrink-0 accent-navy" />
          <span>I confirm that the information and documents I provided are true and belong to me or my organization.</span>
        </label>
        {errors.agreeAccurate && <p role="alert" className={ERR}>{errors.agreeAccurate}</p>}
      </div>
    </div>
  )
}