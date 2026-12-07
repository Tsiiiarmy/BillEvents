import { Field } from '../common/FormField'
import { Chip } from './Chip'
import { EVENT_KINDS, EVENT_SIZES } from '../../data/organizerTypes'

const ERR = 'mt-2 text-xs font-medium text-red-600 dark:text-red-400'

export function validateEvents(d) {
  const x = {}
  if (!d.eventKinds.length) x.eventKinds = 'Choose at least one kind of event.'
  if (d.eventKinds.includes('Other') && d.otherKind.trim().length < 2) x.otherKind = 'Tell us what kind of event.'
  if (!d.eventSize) x.eventSize = 'Choose a typical size.'
  return x
}

export function EventsStep({ data, set, errors }) {
  const kinds = data.eventKinds
  const toggle = (k) => set('eventKinds')(kinds.includes(k) ? kinds.filter((x) => x !== k) : [...kinds, k])

  return (
    <div className="grid gap-8">
      <fieldset>
        <legend className="mb-3 text-sm font-bold">
          What kind of events will you organize?{' '}
          <span className="font-normal text-mortar dark:text-white/60">Choose all that apply.</span>
        </legend>
        <div className="flex flex-wrap gap-2">
          {EVENT_KINDS.map((k) => (
            <Chip key={k} checked={kinds.includes(k)} onChange={() => toggle(k)} invalid={!!errors.eventKinds}>
              {k}
            </Chip>
          ))}
        </div>
        {errors.eventKinds && <p role="alert" className={ERR}>{errors.eventKinds}</p>}
      </fieldset>

      {kinds.includes('Other') && (
        <Field id="otherKind" label="What kind of event?" icon="star" value={data.otherKind}
          onChange={set('otherKind')} error={errors.otherKind} />
      )}

      <fieldset>
        <legend className="mb-3 text-sm font-bold">How many people usually attend?</legend>
        <div className="flex flex-wrap gap-2">
          {EVENT_SIZES.map((s) => (
            <Chip key={s.id} type="radio" name="eventSize" checked={data.eventSize === s.id}
              onChange={() => set('eventSize')(s.id)} invalid={!!errors.eventSize}>
              {s.label}
            </Chip>
          ))}
        </div>
        {errors.eventSize && <p role="alert" className={ERR}>{errors.eventSize}</p>}
      </fieldset>
    </div>
  )
}