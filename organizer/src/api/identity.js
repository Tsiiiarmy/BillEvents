import { api, API_URL } from './client'

/** GET /organizer/identity → { verified, fullName, dateOfBirth, phone, verifiedAt } */
export const getMyIdentity = (opts) => api('/organizer/identity', opts)

// The browser GOES here (it is not a fetch): our server sends it on to Fayda's own page.
export const FAYDA_START_URL = `${API_URL}/organizer/identity/start`