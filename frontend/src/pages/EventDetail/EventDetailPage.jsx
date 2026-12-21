import { Link, useParams, useSearchParams } from 'react-router-dom'
import { CHECKOUT_TTL_MINUTES } from '../../data/checkout'
import { Navbar } from '../../components/layout/Navbar'
import { Footer } from '../../components/layout/Footer'
import { SkipLink } from '../../components/common/SkipLink'
import { Icon } from '../../components/common/Icon'
import { Btn } from '../../components/common/Btn'
import { Reveal } from '../../components/common/Reveal'
import { SaveButton } from '../../components/common/SaveButton'
import { ShareButton } from '../../components/common/ShareButton'
import { EventCard } from '../../components/landing/EventCard'
import { TicketSelector } from '../../components/event/TicketSelector'
import VenueMap from '../../components/event/VenueMap'
import { EventGallery, EventVideo } from '../../components/event/EventMedia'
import { allEvents } from '../../data'
import useLanguage from '../../hooks/useLanguage'
import useEvent from '../../hooks/useEvent'

const GOOD_TO_KNOW = ['event.good1', 'event.good2', 'event.good3']

const initialsOf = (name) =>
  name
    .split(' ')
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0].toUpperCase())
    .join('')

// The browser tab title is set by useRouteTitle (in App.jsx), not here.
export default function EventDetailPage({ theme, toggle }) {
  const { id } = useParams()
  const [params, setParams] = useSearchParams()
  const expired = params.get('expired') === '1'
  const dismissExpired = () => setParams({}, { replace: true })
  const { t, tCategory } = useLanguage()
  const { event, loading, error } = useEvent(id) // the real event, with real ticket prices

  if (loading) {
    return (
      <>
        <SkipLink />
        <Navbar theme={theme} toggle={toggle} />
        <main id="main" aria-busy="true" className="wrap grid min-h-[50vh] place-items-center py-20">
          <p role="status" className="text-mortar dark:text-white/70">{t('event.loading', {}, 'Loading event…')}</p>
        </main>
        <Footer />
      </>
    )
  }

  if (!event) {
    return (
      <>
        <SkipLink />
        <Navbar theme={theme} toggle={toggle} />
        <main id="main" className="wrap grid min-h-[50vh] place-items-center py-20 text-center">
          <div>
            <h1 className="font-heading text-3xl font-bold">{t('event.notFound')}</h1>
            <p className="mt-2 text-mortar dark:text-white/70">
              {error
                ? t('event.loadError', {}, 'We couldn’t load this event. Check your connection and try again.')
                : t('event.notFoundText')}
            </p>
            <Btn as={Link} to="/events" variant="dark" className="mt-6">
              {t('event.browseAll')}
            </Btn>
          </div>
        </main>
        <Footer />
      </>
    )
  }

  const [day, time] = event.date.split(' · ')
  const hasMap = typeof event.lat === 'number' && typeof event.lng === 'number'
  const others = allEvents.filter((e) => e.id !== event.id)
  const related = [
    ...others.filter((e) => e.category === event.category),
    ...others.filter((e) => e.category !== event.category),
  ].slice(0, 4)

  // [icon, label key, value, optional jump link]
  const info = [
    ['calendar', 'event.date', day],
    ['clock', 'event.time', event.ends ? `${time} – ${event.ends}` : time],
    ['pin', 'event.venue', `${event.venue}, ${event.city}`, hasMap ? '#venue' : null],
  ]

  return (
    <>
      <SkipLink />
      <Navbar theme={theme} toggle={toggle} />
      <main id="main">
        <section className={`relative isolate overflow-hidden bg-linear-to-br ${event.grad} text-white`}>
          {event.image && (
            <img
              src={event.image}
              alt=""
              aria-hidden="true"
              className="absolute inset-0 -z-20 h-full w-full scale-125 object-cover blur-2xl"
            />
          )}
          {/* Darker on the title side so white text stays readable on any photo */}
          <div className="absolute inset-0 -z-10 bg-linear-to-b from-navy/85 via-navy/70 to-navy/60 lg:bg-linear-to-r" />
          {!event.image && (
            <Icon
              n={event.icon}
              className="absolute -bottom-10 -right-6 -z-10 h-72 w-72 text-white/15 sm:h-96 sm:w-96"
            />
          )}

          <div className="wrap py-6 sm:py-8">
            {/* Back on the left, Share + Save on the right */}
            <div className="flex items-center justify-between gap-3">
              <Link to="/events" className="inline-flex items-center gap-1.5 text-sm font-bold hover:text-aqua">
                <Icon n="arrow" className="h-4 w-4 rotate-180" />
                {t('event.back')}
              </Link>
              <div className="flex items-center gap-2">
                <ShareButton event={event} tone="overlay" />
                <SaveButton event={event} tone="overlay" />
              </div>
            </div>

            <div className="mt-6 grid items-center gap-6 pb-2 lg:mt-8 lg:grid-cols-[1fr_minmax(0,34rem)] lg:gap-12 lg:pb-6">
              {/* Sharp photo, never shown bigger than it really is */}
              {event.image && (
                <div className="overflow-hidden rounded-3xl shadow-2xl shadow-black/40 ring-1 ring-white/15 lg:order-2">
                  <img
                    src={event.image}
                    alt=""
                    fetchPriority="high"
                    className="aspect-video w-full object-cover"
                  />
                </div>
              )}

              <div className="animate-up lg:order-1">
                <span className="rounded-full bg-white px-3 py-1 text-xs font-bold text-navy">
                  {tCategory(event.cat)}
                </span>
                {event.minAge > 0 && (
                  <span className="ml-2 rounded-full border border-white/70 px-3 py-1 text-xs font-bold">
                    {t('event.agePlus', { age: event.minAge }, `${event.minAge}+`)}
                  </span>
                )}
                <h1 className="mt-3 max-w-3xl font-heading text-3xl font-bold leading-tight sm:text-4xl lg:text-5xl">
                  {event.title}
                </h1>
                <p className="mt-4 flex flex-wrap items-center gap-x-5 gap-y-2 text-sm text-white/85">
                  <span className="inline-flex items-center gap-1.5">
                    <Icon n="calendar" className="h-4 w-4" />
                    {day}
                  </span>
                  <span className="inline-flex items-center gap-1.5">
                    <Icon n="pin" className="h-4 w-4" />
                    {event.venue}, {event.city}
                  </span>
                </p>
              </div>
            </div>
          </div>
        </section>

        <div className="wrap grid gap-10 py-10 lg:grid-cols-[1fr_24rem] lg:items-start">
          <div className="grid gap-10">
            {/* Date · Time · Venue */}
            <div className="grid gap-4 sm:grid-cols-3">
              {info.map(([ic, key, value, href]) => {
                const Tag = href ? 'a' : 'div'
                return (
                  <Tag
                    key={key}
                    href={href ?? undefined}
                    className={`flex items-start gap-3 rounded-2xl bg-mist p-4 dark:bg-navy-2 ${
                      href ? 'transition hover:ring-2 hover:ring-navy/20 focus-visible:outline-2 dark:hover:ring-white/20' : ''
                    }`}
                  >
                    <span className="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-white text-teal dark:bg-navy dark:text-aqua">
                      <Icon n={ic} />
                    </span>
                    <div className="min-w-0">
                      <p className="text-xs text-mortar dark:text-white/60">{t(key)}</p>
                      <p className="font-heading font-bold leading-snug">{value}</p>
                      {href && (
                        <p className="mt-1 text-xs font-semibold text-teal dark:text-aqua">
                          {t('event.seeMap', {}, 'See on map')}
                        </p>
                      )}
                    </div>
                  </Tag>
                )
              })}
            </div>

            {/* About */}
            <section aria-labelledby="about-heading">
              <h2 id="about-heading" className="font-heading text-2xl font-bold">{t('event.about')}</h2>
              {/* The organizer's description — not translated. Their line breaks are kept. */}
              <p className="mt-3 max-w-2xl whitespace-pre-line leading-relaxed text-mortar dark:text-white/75">{event.description}</p>
            </section>

            {/* Video and photos from the organizer */}
            {event.videoLink && (
              <section aria-labelledby="video-heading">
                <h2 id="video-heading" className="font-heading text-2xl font-bold">{t('event.videoHeading', {}, 'Watch')}</h2>
                <div className="mt-4 max-w-3xl">
                  <EventVideo link={event.videoLink} poster={event.image} title={event.title} />
                </div>
              </section>
            )}
            {event.images?.length > 1 && (
              <section aria-labelledby="photos-heading">
                <h2 id="photos-heading" className="font-heading text-2xl font-bold">{t('event.photosHeading', {}, 'Photos')}</h2>
                <div className="mt-4">
                  <EventGallery images={event.images} title={event.title} />
                </div>
              </section>
            )}

            {/* Venue + map */}
            {hasMap && <VenueMap lat={event.lat} lng={event.lng} venue={event.venue} city={event.city} />}

            {/* Organizer */}
            <section aria-labelledby="organizer-heading">
              <h2 id="organizer-heading" className="font-heading text-2xl font-bold">
                {t('event.organizer', {}, 'Organizer')}
              </h2>
              <div className="mt-4 flex items-center gap-4 rounded-2xl border border-black/10 p-4 dark:border-white/10">
                <span
                  aria-hidden="true"
                  className="grid h-12 w-12 shrink-0 place-items-center rounded-full bg-navy font-heading font-bold text-white dark:bg-white dark:text-navy"
                >
                  {initialsOf(event.organizer.name)}
                </span>
                <div className="min-w-0">
                  <p className="font-heading font-bold">{event.organizer.name}</p>
                  {event.organizer.verified && (
                    <p className="mt-1 inline-flex items-center gap-1.5 text-sm font-semibold text-teal dark:text-aqua">
                      <Icon n="shield" className="h-4 w-4" />
                      {t('event.verified', {}, 'Verified organizer')}
                    </p>
                  )}
                </div>
              </div>
            </section>

            {/* Good to know (entry rules) */}
            <section aria-labelledby="good-heading">
              <h2 id="good-heading" className="font-heading text-2xl font-bold">{t('event.goodToKnow')}</h2>
              <ul className="mt-4 grid gap-3 text-mortar dark:text-white/75">
                {event.minAge > 0 && (
                  <li className="flex items-start gap-3">
                    <span className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-full bg-aqua text-navy">
                      <Icon n="user" className="h-3.5 w-3.5" />
                    </span>
                    {t('event.ageRule', { age: event.minAge }, `This event is for people aged ${event.minAge} and over. Bring an ID.`)}
                  </li>
                )}
                {GOOD_TO_KNOW.map((key) => (
                  <li key={key} className="flex items-start gap-3">
                    <span className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-full bg-aqua text-navy">
                      <Icon n="check" className="h-3.5 w-3.5" />
                    </span>
                    {t(key)}
                  </li>
                ))}
              </ul>
            </section>
          </div>

          <aside className="lg:sticky lg:top-24" aria-label={t('event.tickets')}>
            {expired && (
              <div
                role="alert"
                className="mb-4 flex items-start gap-3 rounded-2xl border border-amber-500/40 bg-amber-500/10 p-4 text-sm"
              >
                <Icon n="clock" className="mt-0.5 h-5 w-5 shrink-0 text-amber-600 dark:text-amber-400" />
                <p className="flex-1">{t('event.expired', { minutes: CHECKOUT_TTL_MINUTES })}</p>
                <button
                  type="button"
                  onClick={dismissExpired}
                  aria-label={t('event.dismiss')}
                  className="icon-btn h-8 w-8 shrink-0"
                >
                  <Icon n="x" className="h-4 w-4" />
                </button>
              </div>
            )}
            <TicketSelector event={event} />
          </aside>
        </div>

        <section className="bg-mist py-16 dark:bg-navy-3" aria-label={t('event.more')}>
          <div className="wrap">
            <Reveal>
              <h2 className="mb-8 font-heading text-3xl font-bold">{t('event.related')}</h2>
            </Reveal>
            <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
              {related.map((e, i) => (
                <EventCard key={e.id} e={e} i={i} />
              ))}
            </div>
          </div>
        </section>
      </main>
      <Footer />
    </>
  )
}