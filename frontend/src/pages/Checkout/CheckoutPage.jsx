import { useRef, useState } from "react";
import { Link, Navigate, useNavigate } from "react-router-dom";

import { Icon } from "../../components/common/Icon";
import { Btn } from "../../components/common/Btn";
import { Field } from "../../components/common/FormField";
import { BillPay } from "../../components/common/Brand";
import { CheckoutHeader } from "../../components/checkout/CheckoutHeader";
import { OrderSummary } from "../../components/checkout/OrderSummary";
import { HoldTimer } from "../../components/checkout/HoldTimer";

import useAuth from "../../hooks/useAuth";
import useCheckout from "../../hooks/useCheckout";
import useLanguage from "../../hooks/useLanguage";
import { MAX_PER_TIER } from "../../data/checkout";
import { calcTotals, etb } from "../../utils/money";
import { cancelOrder, createOrder, newCheckoutKey } from "../../api/orders";

// Same rules as AuthPage. If data/patterns.js already exports these, swap to it.
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const PHONE = /^(\+251|251|0)?[79]\d{8}$/;

// "910 111 213" or "0910111213" → "+251910111213", the form the server stores.
function toE164(phone) {
  const d = String(phone ?? "").replace(/[\s()-]/g, "");
  if (/^[79]\d{8}$/.test(d)) return `+251${d}`;
  if (/^0[79]\d{8}$/.test(d)) return `+251${d.slice(1)}`;
  if (/^251[79]\d{8}$/.test(d)) return `+${d}`;
  return d;
}

// What to tell the shopper when the server says no. [translation key, English text]
function explain(err) {
  if (err.status === 409 && /not on sale/i.test(err.message))
    return ["co.errNotOnSale", "This event is no longer on sale."];
  if (err.status === 409) {
    const tier = err.body?.soldOut;
    return tier
      ? [
          null,
          `There aren’t enough “${tier}” tickets left. Choose fewer, or go back and pick another ticket type.`,
        ]
      : [
          "co.errSoldOut",
          "There aren’t enough tickets left for your choice. Choose fewer, or go back and pick another ticket type.",
        ];
  }
  if (err.status === 401)
    return [
      "co.errSignedOut",
      "You’ve been signed out. Sign in again to continue.",
    ];
  if (err.status === 429)
    return ["co.errTooMany", "Too many attempts. Wait a minute and try again."];
  if (err.status === 422) {
    // Show exactly what the server refused, so nobody has to guess.
    const details = Object.entries(err.fields ?? {})
      .map(([field, msg]) => `${field}: ${msg}`)
      .join(" · ");
    return [
      null,
      details
        ? `Please check: ${details}`
        : "Please check your name, email and phone number.",
    ];
  }
  return [null, err.message];
}

export default function CheckoutPage({ theme, toggle }) {
  const navigate = useNavigate();
  const { user, isSignedIn } = useAuth();
  const {
    draft,
    hasDraft,
    expiredEventId,
    setContact,
    setItems,
    setAttempt,
    setOrder,
  } = useCheckout();
  const { t } = useLanguage();

  const [form, setForm] = useState(() => ({
    name: draft?.contact?.name ?? user?.name ?? "",
    email: draft?.contact?.email ?? user?.email ?? "",
    phone: draft?.contact?.phone ?? user?.phone ?? "",
  }));

  // Holds translation KEYS, so errors switch language along with the page.
  const [err, setErr] = useState({});
  const [problem, setProblem] = useState(null); // [key, text] from the server
  const [busy, setBusy] = useState(false);
  const inFlight = useRef(false); // blocks a fast double-click from reserving twice

  // Guards. Hooks above run first so the order never changes.
  if (!hasDraft) {
    return (
      <Navigate
        to={expiredEventId ? `/events/${expiredEventId}?expired=1` : "/events"}
        replace
      />
    );
  }
  if (!isSignedIn) return <Navigate to="/signin?next=/checkout" replace />;

  const totals = calcTotals(draft.items);
  const set = (k) => (val) => setForm((s) => ({ ...s, [k]: val }));

  const change = (id, d) => {
    const next = draft.items
      .map((i) =>
        i.id === id
          ? { ...i, qty: Math.min(MAX_PER_TIER, Math.max(0, i.qty + d)) }
          : i,
      )
      .filter((i) => i.qty > 0);
    if (next.length) setItems(next);
  };

  const submit = async (e) => {
    e.preventDefault();
    if (inFlight.current) return;

    const x = {};
    if (form.name.trim().length < 2) x.name = "co.errName";
    if (!EMAIL.test(form.email.trim())) x.email = "co.errEmail";
    if (!PHONE.test(form.phone.replace(/\s/g, ""))) x.phone = "co.errPhone";
    setErr(x);
    if (Object.keys(x).length) return;

    const contact = {
      name: form.name.trim(),
      email: form.email.trim(),
      phone: form.phone.replace(/\s/g, ""),
    };
    setContact(contact);

    // A fingerprint of exactly what is being bought and for whom.
    const sig = JSON.stringify([
      draft.items.map((i) => [i.id, i.qty]),
      contact,
    ]);

    // Already reserved, and nothing changed since? Straight on to payment.
    if (draft.order?.sig === sig) return navigate("/checkout/payment");

    inFlight.current = true;
    setBusy(true);
    setProblem(null);
    try {
      // Something changed after reserving: give the old tickets back first.
      if (draft.order) {
        await cancelOrder(draft.order.ref).catch(() => {});
        setOrder(null);
      }

      // One key per attempt, saved BEFORE the request leaves. If the network drops
      // and they press the button again, the same key goes out and the server
      // answers with the same order instead of reserving twice.
      let key =
        draft.attempt?.sig === sig ? draft.attempt.key : newCheckoutKey();
      setAttempt({ sig, key });

      const wanted = {
        eventId: draft.eventId,
        items: draft.items.map((i) => ({ tierId: i.id, quantity: i.qty })),
        contact: { ...contact, phone: toE164(contact.phone) },
      };
      let order = await createOrder(wanted, key);
      if (order.status !== "pending") {
        // That key belongs to an order that has since ended. This is a new attempt.
        key = newCheckoutKey();
        setAttempt({ sig, key });
        order = await createOrder(wanted, key);
      }

      // From here the SERVER's numbers are the truth.
      setOrder({
        ref: order.ref,
        sig,
        subtotal: order.subtotalSantim / 100,
        serviceFee: order.feeSantim / 100,
        total: order.totalSantim / 100,
      });
      navigate("/checkout/payment");
    } catch (error) {
      setProblem(explain(error));
      setBusy(false);
      inFlight.current = false;
      requestAnimationFrame(() =>
        document.getElementById("checkout-problem")?.focus(),
      );
    }
  };

  const errorText = (k) => (err[k] ? t(err[k]) : undefined);

  const stepper =
    "grid h-8 w-8 place-items-center rounded-full border border-navy/20 transition hover:bg-navy/10 disabled:opacity-30 disabled:hover:bg-transparent dark:border-white/25 dark:hover:bg-white/10";
  const card =
    "rounded-3xl border border-navy/10 bg-white p-5 sm:p-6 dark:border-white/10 dark:bg-navy-2";

  return (
    <div className="min-h-screen">
      <CheckoutHeader
        theme={theme}
        toggle={toggle}
        current="details"
        backTo={`/events/${draft.eventId}`}
        backLabel={t("co.backToEvent")}
      />

      <main id="main" className="wrap py-8 sm:py-12">
        <h1 className="font-heading text-3xl font-bold sm:text-4xl">
          {t("co.title")}
        </h1>
        <p className="mt-2 text-mortar dark:text-white/70">{t("co.lead")}</p>
        <div className="mt-4">
          <HoldTimer startedAt={draft.startedAt} />
        </div>

        <div className="mt-8 grid items-start gap-6 lg:grid-cols-[1fr_380px] lg:gap-8">
          {/* Left: tickets + details */}
          <div className="grid gap-6">
            {problem && (
              <div
                id="checkout-problem"
                role="alert"
                tabIndex={-1}
                className="flex items-start gap-3 rounded-2xl border border-red-500/40 bg-red-500/10 p-4 outline-none"
              >
                <Icon
                  n="alert"
                  className="mt-0.5 h-5 w-5 shrink-0 text-red-600 dark:text-red-400"
                />
                <div>
                  <p className="font-heading font-bold text-red-700 dark:text-red-300">
                    {t(
                      "co.problemTitle",
                      null,
                      "We couldn’t reserve your tickets",
                    )}
                  </p>
                  <p className="mt-1 text-sm text-mortar dark:text-white/70">
                    {problem[0] ? t(problem[0], null, problem[1]) : problem[1]}
                  </p>
                </div>
              </div>
            )}

            <section className={card} aria-labelledby="tickets-h">
              <div className="flex items-baseline justify-between gap-3">
                <h2 id="tickets-h" className="font-heading text-lg font-bold">
                  {t("co.yourTickets")}
                </h2>
                <Link
                  to={`/events/${draft.eventId}`}
                  className="text-sm font-bold text-teal hover:underline dark:text-aqua"
                >
                  {t("co.change")}
                </Link>
              </div>

              <ul className="mt-4 grid gap-3">
                {draft.items.map((i) => (
                  <li
                    key={i.id}
                    className="flex items-center justify-between gap-3 rounded-2xl border border-navy/10 p-4 dark:border-white/15"
                  >
                    <div className="min-w-0">
                      <p className="font-heading font-bold">{i.name}</p>
                      <p className="text-sm text-mortar dark:text-white/60">
                        {i.price
                          ? t("co.each", { price: etb(i.price) })
                          : t("card.free")}
                      </p>
                    </div>
                    <div
                      className="flex items-center gap-2.5"
                      role="group"
                      aria-label={t("sel.qtyGroup", { name: i.name })}
                    >
                      <button
                        type="button"
                        onClick={() => change(i.id, -1)}
                        disabled={busy || totals.qty <= 1}
                        aria-label={t("sel.remove", { name: i.name })}
                        className={stepper}
                      >
                        <Icon n="minus" className="h-3.5 w-3.5" />
                      </button>
                      <span
                        className="w-5 text-center font-bold"
                        aria-live="polite"
                      >
                        {i.qty}
                      </span>
                      <button
                        type="button"
                        onClick={() => change(i.id, 1)}
                        disabled={busy || i.qty >= MAX_PER_TIER}
                        aria-label={t("sel.add", { name: i.name })}
                        className={stepper}
                      >
                        <Icon n="plus" className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </li>
                ))}
              </ul>

              <p className="mt-3 text-xs text-mortar dark:text-white/55">
                {t("co.atLeastOne")}
              </p>
            </section>

            <section className={card} aria-labelledby="details-h">
              <h2 id="details-h" className="font-heading text-lg font-bold">
                {t("co.holder")}
              </h2>
              <p className="mt-1 text-sm text-mortar dark:text-white/60">
                {t("co.holderLead")}
              </p>

              <form
                onSubmit={submit}
                noValidate
                className="mt-5 grid gap-5"
                id="checkout-form"
              >
                <Field
                  id="co-name"
                  label={t("co.name")}
                  icon="user"
                  autoComplete="name"
                  placeholder="Abebe Kebede"
                  value={form.name}
                  onChange={set("name")}
                  error={errorText("name")}
                />
                <Field
                  id="co-email"
                  label={t("co.email")}
                  icon="mail"
                  type="email"
                  autoComplete="email"
                  placeholder="you@example.com"
                  hint={t("co.emailHint")}
                  value={form.email}
                  onChange={set("email")}
                  error={errorText("email")}
                />
                <Field
                  id="co-phone"
                  label={t("co.phone")}
                  icon="phone"
                  prefix="+251"
                  inputMode="tel"
                  autoComplete="tel-national"
                  placeholder="911 234 567"
                  hint={t("co.phoneHint")}
                  value={form.phone}
                  onChange={set("phone")}
                  error={errorText("phone")}
                />
              </form>
            </section>

            <p className="flex items-start gap-2 text-xs text-mortar dark:text-white/55">
              <Icon n="info" className="h-4 w-4 shrink-0" />
              {t(
                "co.simulated",
                null,
                "Payment is simulated for now: nobody is charged. Your tickets are reserved for 30 minutes when you continue.",
              )}
            </p>
          </div>

          {/* Right: summary */}
          <div className="lg:sticky lg:top-36">
            <OrderSummary draft={draft} totals={totals}>
              <Btn
                type="submit"
                form="checkout-form"
                disabled={busy}
                className="mt-5 w-full bg-aqua py-3.5 text-base text-navy disabled:pointer-events-none disabled:opacity-60"
              >
                {busy
                  ? t("co.reserving", null, "Reserving your tickets…")
                  : t("co.continue")}
                {!busy && (
                  <Icon
                    n="arrow"
                    className="h-4 w-4 transition group-hover:translate-x-1"
                  />
                )}
              </Btn>

              <p className="mt-4 flex items-center justify-center gap-2 text-xs text-mortar dark:text-white/60">
                {t("co.poweredBy")} <BillPay theme={theme} className="h-4" />
              </p>
            </OrderSummary>
          </div>
        </div>
      </main>
    </div>
  );
}
