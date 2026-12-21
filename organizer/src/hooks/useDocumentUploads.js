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
 * Choosing a file only keeps it here, in the browser: an application doesn't exist
 * on the server until Submit. `uploadAll` then really sends them, with real progress.
 *
 * docs: id → { name, size, type, previewUrl, status, progress, sent }
 *   status 'done' + sent false  = chosen, waiting for Submit
 *   status 'uploading'          = on its way to the server
 *   status 'done' + sent true   = safely on the server
 */
export default function useDocumentUploads() {
  const [docs, setDocs] = useState({})
  const [errors, setErrors] = useState({}) // id → message
  const files = useRef({}) // id → the real File (can't live in state that gets saved)
  const urls = useRef({})
  const sent = useRef({})  // id → true once the server has it

  const patch = (id, change) => setDocs((d) => (d[id] ? { ...d, [id]: { ...d[id], ...change } } : d))

  const forget = (id) => {
    if (urls.current[id]) URL.revokeObjectURL(urls.current[id])
    delete urls.current[id]
    delete files.current[id]
    delete sent.current[id]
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
   * Sends every document the server doesn't have yet, one at a time.
   * Returns the ids that failed, so the page can offer "try again".
   * Calling it again only retries those: nothing is sent twice.
   */
  const uploadAll = async (ref, token) => {
    const failed = []
    for (const id of Object.keys(files.current)) {
      if (sent.current[id]) continue
      patch(id, { status: 'uploading', progress: 0 })
      setErrors((e) => ({ ...e, [id]: undefined }))
      try {
        await uploadDocument(ref, token, id, files.current[id], (progress) => patch(id, { progress }))
        sent.current[id] = true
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