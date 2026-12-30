# BillEvents: project status

31 December 2026. Tsion Getachew.

BillEvents works from end to end on a development laptop: an organizer applies, staff review, the organizer publishes an event, customers buy tickets, and the door checks them. Payment is simulated. It is not online yet.

## Needed from BillPay

These block the next stages. The first three may take time to arrange.

| # | Decision or access | Why it matters |
|---|---|---|
| 1 | **Fayda production access.** BillPay registers at partner.fayda.et and Fayda reviews it. | Real people cannot verify until then. Only the test IDs work today. |
| 2 | **BillPay payment API**: documentation, test account, how a payment is confirmed. | Payment is simulated. |
| 3 | **Email and SMS provider.** | Needed for account verification, password reset, ticket delivery and decision notices. |
| 4 | **Hosting**: where it runs, who manages the database and backups. | Nothing is online yet. |
| 5 | **Must identity documents stay in Ethiopia?** | Decides whether foreign cloud hosting is possible. |
| 6 | **Service fee.** Placeholder: 5% per ticket, minimum 10 birr, maximum 150 birr, free tickets no fee. | Customers see this price. |
| 7 | **Second sign-in step for staff**: authenticator app, SMS or other. | Staff can open identity documents. |
| 8 | **Owner account recovery**: who can restore access. | There is no recovery path today. |
| 9 | **Door checks without internet**: needed for launch? | The door needs a connection today. |
| 10 | **Who may publish an approved event**: the organizer only, or staff too? | Today the organizer publishes. |
| 11 | **Organizer name shown to the public.** | Affects the event page. |
| 12 | **Company standards**: Go libraries (sqlc and pgx are used) and the Docker Desktop licence. | Easier to change early. |

## What works

**Organizers**
- Sign up, verify identity with Fayda (test environment), apply with documents, and see the decision without refreshing.
- Create events with photos, ticket types, quantities, age limit and a video link, then submit and publish.
- Check tickets at the door.

**Customers**
- Browse events, sign up, buy tickets, and see them with a signed QR code.
- Change their profile and password.

**Staff (back office)**
- Seven roles, enforced by the server: owner, admin, compliance, events, finance, support, auditor.
- Review applications and events. Every decision is recorded with a name and reason, and cannot be edited.
- View orders, door activity, accounts, sign-ins, organizers and audit logs. The owner manages staff roles.

## What is simulated or limited

- **Payment** is simulated. In production the server refuses it.
- **Fayda** uses its public test environment.
- **No email or SMS.** Decisions appear only inside the portal.
- Some newer texts exist only in English.

## How it is protected

- Passwords are hashed with bcrypt. Sessions live on the server, in cookies that page scripts cannot read.
- Identity comes only from Fayda's signed answer. The browser cannot send or change it.
- Identity documents are in a private folder that only permitted staff can open.
- Every upload is checked by its content and scanned by ClamAV before it is saved. If the scanner is down, uploads are refused.
- Two buyers cannot get the same last ticket: stock is reserved in one database step.
- Ticket codes are signed, and each ticket can enter only once.
- Sign-in, sign-up and identity checks are rate limited.

## Not built yet

Real payments, email and SMS, password reset, hosting, a second sign-in step for staff, offline door checks, extra door staff, refunds, payouts to organizers, and reports.

## Before going live

- [ ] Fayda production access and settings
- [ ] Real payments, tested with refunds and failed payments
- [ ] Email or SMS, including password reset
- [ ] Second sign-in step for staff
- [ ] HTTPS, encrypted disk, and backups that have been restored once as a test
- [ ] New secrets, never the development ones
- [ ] ClamAV running, on a server with at least 3 GiB of memory for it
- [ ] Terms, privacy text and data retention approved by BillPay
- [ ] Security review by someone other than the developer
- [ ] All texts translated