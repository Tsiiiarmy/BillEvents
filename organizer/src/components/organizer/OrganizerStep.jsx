import { Icon } from '../common/Icon'
import { Field, SelectField } from '../common/FormField'
import { OptionCard } from './OptionCard'
import { DocumentUpload } from './DocumentUpload'
import { Chip } from './Chip'
import { CITIES } from '../../data/organizer'
import { ENABLED_TYPES, typeById, questionsFor, docsFor } from '../../data/organizerTypes'

const ERR = 'mt-2 text-xs font-medium text-red-600 dark:text-red-400'

export function validateOrganizer(d, { docs }) {
  const x = {}
  const type = typeById(d.organizerType)
  if (!type) return { organizerType: 'Choose the option that describes you.' }
  if (type.orgName && d.orgName.trim().length < 2) x.orgName = `Enter your ${type.orgName.toLowerCase()}.`
  if (type.merchantId && d.merchantId.trim().length < 4) x.merchantId = 'Enter your BillPay merchant ID.'
  if (!d.city) x.city = 'Select your city.'
  questionsFor(d.organizerType).forEach((q) => {
    if (typeof d.answers[q.doc] !== 'boolean') x[`q_${q.doc}`] = 'Please answer this question.'
  })
  docsFor(d.organizerType, d.answers).forEach((doc) => {
    const f = docs[doc.id]
    if (!f) x[doc.id] = `Please upload: ${doc.title}.`
    else if (f.status === 'uploading') x[doc.id] = 'Please wait for this upload to finish.'
  })
  return x
}

export function OrganizerStep({ data, set, errors, uploads, clearError }) {
  const type = typeById(data.organizerType)
  const questions = questionsFor(data.organizerType)
  const docs = docsFor(data.organizerType, data.answers)

  const answer = (docId, value) => {
    set('answers')({ ...data.answers, [docId]: value })
    clearError(`q_${docId}`)
  }

  return (
    <div className="grid gap-8">
      <fieldset>
        <legend className="mb-3 text-sm font-bold">Which describes you best?</legend>
        <div className="grid gap-4 sm:grid-cols-2">
          {ENABLED_TYPES.map((t) => (
            <OptionCard key={t.id} name="organizerType" value={t.id} checked={data.organizerType === t.id}
              onChange={set('organizerType')} error={errors.organizerType}
              icon={t.icon} title={t.title} text={t.text} />
          ))}
        </div>
        {errors.organizerType && <p role="alert" className={ERR}>{errors.organizerType}</p>}
      </fieldset>

      {type && (
        <div key={type.id} className="animate-up grid gap-6 border-t border-navy/10 pt-6 dark:border-white/10">
          {type.note && (
            <p className="flex gap-3 rounded-2xl bg-mist p-4 text-sm text-mortar dark:bg-navy dark:text-white/70">
              <Icon n="info" className="mt-0.5 h-5 w-5 shrink-0 text-teal dark:text-aqua" />
              {type.note}
            </p>
          )}

          {type.orgName && (
            <Field id="orgName" label={type.orgName} icon="building" autoComplete="organization"
              value={data.orgName} onChange={set('orgName')} error={errors.orgName} />
          )}
          {type.merchantId && (
            <Field id="merchantId" label="BillPay merchant ID" icon="wallet"
              hint="You’ll find it in your BillPay merchant account."
              value={data.merchantId} onChange={set('merchantId')} error={errors.merchantId} />
          )}
          <SelectField id="city" label="Which city are you based in?" options={CITIES}
            value={data.city} onChange={set('city')} error={errors.city} />

          {questions.map((q) => (
            <fieldset key={q.doc}>
              <legend className="mb-2 text-sm font-bold">{q.ask}</legend>
              <div className="flex gap-2">
                {[[true, 'Yes'], [false, 'No']].map(([v, label]) => (
                  <Chip key={label} type="radio" name={`q_${q.doc}`} checked={data.answers[q.doc] === v}
                    onChange={() => answer(q.doc, v)} invalid={!!errors[`q_${q.doc}`]}>
                    {label}
                  </Chip>
                ))}
              </div>
              {errors[`q_${q.doc}`] && <p role="alert" className={ERR}>{errors[`q_${q.doc}`]}</p>}
            </fieldset>
          ))}

          {docs.length > 0 && (
            <div className="grid gap-6">
              <div>
                <h2 className="font-heading text-lg font-bold">Documents ({docs.length})</h2>
                <p className="mt-1 text-sm text-mortar dark:text-white/70">
                  Clear photos or scans work best. For now, files stay in this browser and aren’t sent anywhere.
                </p>
              </div>
              {docs.map((doc) => (
                <DocumentUpload key={doc.id} doc={doc} file={uploads.docs[doc.id]}
                  error={errors[doc.id] || uploads.errors[doc.id]}
                  onSelect={(f) => { clearError(doc.id); uploads.add(doc.id, f) }}
                  onRemove={() => uploads.remove(doc.id)} />
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  )
}