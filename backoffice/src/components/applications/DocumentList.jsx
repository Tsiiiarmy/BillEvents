import { useRef, useState } from 'react'
import { Icon } from '../common/Icon'
import { btnGhostSm, divide, muted } from '../ui/styles'
import { getDocumentBlob } from '../../api/staff'
import { humanize } from '../../data/labels'
import { fmtDateTime } from '../../utils/format'

const size = (bytes) => (bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`)

/**
 * An application's KYC documents. "View" opens one in a large pop-up on the same page,
 * so a reviewer can read it without leaving the application.
 */
export function DocumentList({ appRef, docs }) {
  const dialog = useRef(null)
  const [view, setView] = useState(null) // { doc, url }
  const [busy, setBusy] = useState('')
  const [error, setError] = useState(null)

  const open = async (doc) => {
    if (busy) return
    setBusy(doc.id); setError(null)
    try {
      const blob = await getDocumentBlob(appRef, doc.id)
      // A temporary address that points at the bytes in this tab's memory. Nobody else can open it.
      setView({ doc, url: URL.createObjectURL(blob) })
      dialog.current?.showModal()
    } catch (err) {
      setError(err)
    }
    setBusy('')
  }
  const close = () => dialog.current?.close()
  // Closing wipes the copy from memory.
  const onClose = () => { if (view) URL.revokeObjectURL(view.url); setView(null) }

  if (docs.length === 0) {
    return <p className={`px-5 py-4 text-sm ${muted}`}>The applicant uploaded no documents. Ask for them with “Request changes”.</p>
  }

  return (
    <>
      <ul className={`px-5 ${divide}`}>
        {docs.map((d) => (
          <li key={d.id} className="flex items-center gap-3 py-3">
            <span className="grid h-10 w-10 shrink-0 place-items-center rounded-lg bg-navy/5 dark:bg-white/10"><Icon n="file" className="h-5 w-5" /></span>
            <span className="min-w-0 flex-1">
              <span className="block text-sm font-bold">{humanize(d.type)}</span>
              <span className={`block truncate text-xs ${muted}`}>{d.fileName}, {size(d.sizeBytes)}, {d.contentType === 'application/pdf' ? 'PDF' : 'image'}, uploaded {fmtDateTime(d.uploadedAt)}</span>
            </span>
            <button type="button" onClick={() => open(d)} disabled={!!busy} className={btnGhostSm}>
              <Icon n="eye" className="h-3.5 w-3.5" />{busy === d.id ? 'Opening…' : 'View'}
            </button>
          </li>
        ))}
      </ul>
      {error && <p role="alert" className="px-5 pb-4 text-sm font-medium text-red-700 dark:text-red-300">That document didn’t open: {error.message}</p>}

      <dialog ref={dialog} onClose={onClose} onClick={(e) => { if (e.target === dialog.current) close() }}
        className="m-auto w-[min(94vw,64rem)] overflow-hidden rounded-xl bg-white p-0 text-navy shadow-2xl backdrop:bg-navy/80 dark:bg-navy-2 dark:text-white">
        {view && (
          <>
            <div className="flex items-center gap-3 border-b border-navy/10 px-5 py-3 dark:border-white/10">
              <div className="min-w-0 flex-1">
                <p className="text-sm font-bold">{humanize(view.doc.type)}</p>
                <p className={`truncate text-xs ${muted}`}>{view.doc.fileName}</p>
              </div>
              <button type="button" onClick={close} aria-label="Close document" className="grid h-9 w-9 place-items-center rounded-full transition hover:bg-navy/10 dark:hover:bg-white/10">
                <Icon n="x" className="h-5 w-5" />
              </button>
            </div>
            <div className="grid max-h-[82vh] place-items-center overflow-auto bg-mist dark:bg-navy-3">
              {view.doc.contentType === 'application/pdf'
                ? <iframe src={view.url} title={view.doc.fileName} className="h-[82vh] w-full" />
                : <img src={view.url} alt={`${humanize(view.doc.type)} uploaded by the applicant`} className="max-h-[82vh] max-w-full" />}
            </div>
          </>
        )}
      </dialog>
    </>
  )
}