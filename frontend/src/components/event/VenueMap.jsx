import { useEffect, useRef } from 'react'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import { Icon } from '../common/Icon'
import useLanguage from '../../hooks/useLanguage'
import { prefersReducedMotion } from '../../utils/motion'

// Our own pin drawn with CSS (.venue-pin in index.css).
// Leaflet's default pin uses image files that break with Vite.
const PIN = L.divIcon({
  className: '',
  html: '<span class="venue-pin" aria-hidden="true"></span>',
  iconSize: [28, 28],
  iconAnchor: [14, 34],
})

export default function VenueMap({ lat, lng, venue, city }) {
  const { t } = useLanguage()
  const box = useRef(null)

  useEffect(() => {
    if (!box.current) return
    const calm = prefersReducedMotion()

    const map = L.map(box.current, {
      center: [lat, lng],
      zoom: 16,
      scrollWheelZoom: false, // don't hijack page scrolling
      zoomAnimation: !calm,
      fadeAnimation: !calm,
      markerZoomAnimation: !calm,
    })

    L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
      maxZoom: 19,
      attribution:
        '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors',
    }).addTo(map)

    L.marker([lat, lng], { icon: PIN, title: venue, keyboard: false }).addTo(map)

    return () => map.remove() // clean up when leaving the page
  }, [lat, lng, venue])

  const directionsUrl = `https://www.google.com/maps/dir/?api=1&destination=${lat},${lng}`

  return (
    <section id="venue" aria-labelledby="venue-heading">
      <h2 id="venue-heading" className="font-heading text-2xl font-bold">
        {t('event.venueTitle', {}, 'Venue')}
      </h2>

      <p className="mt-3 flex items-center gap-2 text-mortar dark:text-white/75">
        <Icon n="pin" className="h-5 w-5 shrink-0" />
        {venue}, {city}
      </p>

      <div
        ref={box}
        role="region"
        aria-label={t('event.mapLabel', { venue }, `Map showing ${venue}`)}
        className="isolate mt-4 h-64 w-full overflow-hidden rounded-2xl border border-black/10 sm:h-80 dark:border-white/10"
      />

      <a
        href={directionsUrl}
        target="_blank"
        rel="noopener noreferrer"
        className="mt-4 inline-flex items-center gap-2 rounded-full bg-navy px-5 py-2.5 text-sm font-semibold text-white hover:bg-navy/90 focus-visible:outline-2 focus-visible:outline-offset-2 dark:bg-white dark:text-navy"
      >
        <Icon n="arrow" className="h-4 w-4" />
        {t('event.directions', {}, 'Get directions')}
      </a>
    </section>
  )
}