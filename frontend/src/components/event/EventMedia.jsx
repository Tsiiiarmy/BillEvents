import { useRef, useState } from 'react'
import { Icon } from '../common/Icon'
import useLanguage from '../../hooks/useLanguage'

// Turns a YouTube or Vimeo link into the address of its embeddable player.
// Anything we don't recognise returns null, and the page shows a plain link instead.
function playerUrl(link) {
  try {
    const u = new URL(link)
    const host = u.hostname.replace(/^(www|m)\./, '')
    if (host === 'youtu.be' || host === 'youtube.com') {
      const id = host === 'youtu.be'
        ? u.pathname.slice(1)
        : u.searchParams.get('v') ?? u.pathname.match(/^\/(?:shorts|embed|live)\/([^/]+)/)?.[1]
      if (id && /^[\w-]{6,20}$/.test(id)) return `https://www.youtube-nocookie.com/embed/${id}?autoplay=1&rel=0`
    }
    if (host === 'vimeo.com') {
      const id = u.pathname.match(/^\/(\d{6,12})/)?.[1]
      if (id) return `https://player.vimeo.com/video/${id}?autoplay=1`
    }
  } catch { /* not a link at all */ }
  return null
}

/** The organizer's video. Nothing loads from YouTube or Vimeo until the visitor presses play. */
export function EventVideo({ link, poster, title }) {
  const { t } = useLanguage()
  const [playing, setPlaying] = useState(false)
  const src = playerUrl(link)

  if (!src) {
    return (
      <a href={link} target="_blank" rel="noreferrer" className="inline-flex items-center gap-2 font-bold text-teal hover:underline dark:text-aqua">
        <Icon n="globe" className="h-4 w-4" />{t('event.watchVideo', {}, 'Watch the video')}
      </a>
    )
  }
  return (
    <div className="relative aspect-video overflow-hidden rounded-3xl bg-navy shadow-xl shadow-navy/10">
      {playing ? (
        <iframe src={src} title={`${title}: ${t('event.video', {}, 'video')}`} allow="autoplay; encrypted-media; picture-in-picture; fullscreen" allowFullScreen
          referrerPolicy="strict-origin-when-cross-origin" className="absolute inset-0 h-full w-full" />
      ) : (
        <button type="button" onClick={() => setPlaying(true)} className="group absolute inset-0 grid place-items-center">
          {poster && <img src={poster} alt="" className="absolute inset-0 h-full w-full object-cover opacity-60" />}
          <span className="relative grid h-20 w-20 place-items-center rounded-full bg-white text-navy shadow-2xl transition group-hover:scale-110 motion-reduce:group-hover:scale-100">
            <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" className="ml-1 h-8 w-8"><path d="M8 5v14l11-7z" /></svg>
          </span>
          <span className="sr-only">{t('event.playVideo', {}, 'Play the video')}</span>
        </button>
      )}
    </div>
  )
}

/** A grid of the organizer's photos. Press one to see it large; Escape closes it. */
export function EventGallery({ images, title }) {
  const { t } = useLanguage()
  const dialog = useRef(null)
  const [at, setAt] = useState(null)

  const open = (i) => { setAt(i); dialog.current?.showModal() }
  const close = () => dialog.current?.close()
  const step = (by) => setAt((i) => (i + by + images.length) % images.length)
  const control = 'grid h-11 w-11 place-items-center rounded-full bg-white text-navy shadow-lg transition hover:bg-mist'

  return (
    <>
      <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
        {images.map((img, i) => (
          <li key={img.id}>
            <button type="button" onClick={() => open(i)} className="block aspect-video w-full overflow-hidden rounded-2xl bg-mist dark:bg-navy-2">
              <img src={img.url} alt={`${title}: ${t('event.photo', {}, 'photo')} ${i + 1}`} loading="lazy"
                className="h-full w-full object-cover transition duration-300 hover:scale-105 motion-reduce:hover:scale-100" />
            </button>
          </li>
        ))}
      </ul>

      <dialog ref={dialog} onClose={() => setAt(null)} onClick={(e) => { if (e.target === dialog.current) close() }}
        onKeyDown={(e) => { if (e.key === 'ArrowRight') step(1); if (e.key === 'ArrowLeft') step(-1) }}
        className="m-auto max-h-[92vh] max-w-[94vw] bg-transparent p-0 backdrop:bg-navy/90">
        {at !== null && (
          <figure className="grid justify-items-center gap-4">
            <img src={images[at].url} alt={`${title}: ${t('event.photo', {}, 'photo')} ${at + 1}`} className="max-h-[80vh] max-w-full rounded-2xl" />
            <figcaption className="flex items-center gap-3">
              {images.length > 1 && <button type="button" onClick={() => step(-1)} aria-label={t('event.prevPhoto', {}, 'Previous photo')} className={control}><Icon n="arrow" className="h-5 w-5 rotate-180" /></button>}
              <span className="rounded-full bg-white px-4 py-2 text-sm font-bold text-navy">{at + 1} / {images.length}</span>
              {images.length > 1 && <button type="button" onClick={() => step(1)} aria-label={t('event.nextPhoto', {}, 'Next photo')} className={control}><Icon n="arrow" className="h-5 w-5" /></button>}
              <button type="button" onClick={close} aria-label={t('event.closePhoto', {}, 'Close')} className={control}><Icon n="x" className="h-5 w-5" /></button>
            </figcaption>
          </figure>
        )}
      </dialog>
    </>
  )
}