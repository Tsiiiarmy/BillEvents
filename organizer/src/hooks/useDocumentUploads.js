import { useEffect, useRef, useState } from 'react'
import { UPLOAD_RULES } from '../data/organizer'
import { uploadDocument } from '../api/applications'

export const formatSize = (bytes) => (bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`)

function check(file) {
  if (!UPLOAD_RULES.types.includes(file.type)) return `That file type isn’t accepted. Please upload a ${UPLOAD_RULES.label} file.`
  if (file.size === 0) return 'That file appears to be empty. Please choose another one.'
  if (file.size > UPLOAD_RULES.maxMB * 1024 * 1024) return `That file is too large (${formatSize(file.size)}). The limit is ${UPLOAD_RULES.maxMB} MB.`
  return null
}

/**
 * Holds the applicant's documents.
 * Choosing a file only keeps it here, in the browser, until Submit; `uploadAll` then
 * really sends them, with real progress.
 *
 * initial: documents the server ALREADY has (when updating an application). They show
 * as uploaded and are not sent again unless replaced.
 *
 * docs: id → { name, size, type, previewUrl, status, progress, sent }
 *   status 'done' + sent false  = chosen, waiting for Submit
 *   status 'uploading'          = on its way to the server
 *   status 'done' + sent true   = safely on the server
 */
export default function useDocumentUploads(initial = {}) {
  const [docs, setDocs] = useState(initial)
  const [errors, setErrors] = useState({}) // id → message
  const files = useRef({}) // id → the real File (can't live in state that gets saved)
  const urls = useRef({})

  const patch = (id, change) => setDocs((d) => (d[id] ? { ...d, [id]: { ...d[id], ...change } } : d))

  const forget = (id) => {
    if (urls.current[id]) URL.revokeObjectURL(urls.current[id])
    delete urls.current[id]
    delete files.current[id]
  }

  const add = (id, file) => {
    const problem = check(file)
    if (problem) { setErrors((e) => ({ ...e, [id]: problem })); return } // an existing file is kept if a replacement is rejected
    forget(id)
    const previewUrl = file.type.startsWith('image/') ? URL.createObjectURL(file) : null
    urls.current[id] = previewUrl
    files.current[id] = file
    setErrors((e) => ({ ...e, [id]: undefined }))
    setDocs((d) => ({ ...d, [id]: { name: file.name, size: file.size, type: file.type, previewUrl, status: 'done', progress: 100, sent: false } }))
  }

  const remove = (id) => {
    forget(id)
    setDocs((d) => { const n = { ...d }; delete n[id]; return n })
    setErrors((e) => ({ ...e, [id]: undefined }))
  }

  /**
   * Sends every newly chosen document, one at a time, to the signed-in account's application.
   * Returns the ids that failed, so the page can offer "try again".
   * A file that arrives is dropped from the to-send list: nothing is sent twice.
   */
  const uploadAll = async () => {
    const failed = []
    for (const id of Object.keys(files.current)) {
      patch(id, { status: 'uploading', progress: 0 })
      setErrors((e) => ({ ...e, [id]: undefined }))
      try {
        await uploadDocument(id, files.current[id], (progress) => patch(id, { progress }))
        delete files.current[id]
        patch(id, { status: 'done', progress: 100, sent: true })
      } catch (err) {
        failed.push(id)
        patch(id, { status: 'done', progress: 0, sent: false })
        setErrors((e) => ({ ...e, [id]: err.message }))
      }
    }
    return failed
  }

  useEffect(() => () => Object.keys(urls.current).forEach(forget), []) // tidy up on leaving the page

  return { docs, errors, add, remove, uploadAll }
}