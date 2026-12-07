// ─── DEMO ONLY ───
// The real check happens on our BACKEND through Fayda eSignet (OpenID Connect):
// the person proves who they are on Fayda's own page, and our server receives their
// verified details. This file only simulates the result so the form can be built now.

const VALID = /^(\d{12}|\d{16})$/ // FIN = 12 digits, FAN = 16 digits 

export const cleanNumber = (s) => s.replace(/\D/g, '')
export const isFaydaNumber = (s) => VALID.test(cleanNumber(s))

export function verifyWithFayda(number) {
  return new Promise((resolve, reject) => {
    setTimeout(() => {
      const n = cleanNumber(number)
      if (!VALID.test(n)) return reject(new Error('invalid'))
      if (n.endsWith('0000')) return reject(new Error('not_found')) // demo: test the failure path
      resolve({
        verified: true,
        verifiedAt: new Date().toISOString(),
        last4: n.slice(-4),
        fullName: 'Abebe Kebede',
        phone: '+251 911 234 567',
        dateOfBirth: '1995-03-14',
        gender: 'Male',
        region: 'Addis Ababa',
      })
    }, 1200)
  })
}
