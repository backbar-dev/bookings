// The app's behaviour. Alpine's CSP build cannot evaluate expressions written
// in the HTML, so every component is defined here with Alpine.data and the
// templates refer to it by name (x-data="bookingForm"). Attributes may name a
// property or call a method, nothing more.
document.addEventListener("alpine:init", () => {
  // The masthead menu on narrow screens.
  Alpine.data("menu", () => ({
    open: false,
    toggle() { this.open = !this.open; },
    get expanded() { return this.open ? "true" : "false"; },
    get menuClass() { return this.open ? "is-open" : ""; },
  }));

  const isVisitReset = xhr => xhr?.status === 409 &&
    xhr.getResponseHeader("HX-Redirect") === "/bookings?visit=ended";

  // A draft and a cancellation can be outstanding at the same time.
  const warnBeforeLeaving = event => {
    event.preventDefault();
    event.returnValue = true;
  };

  // A separate listener keeps settling a write from clearing the draft guard.
  const warnPendingWrite = event => warnBeforeLeaving(event);
  const finishWrite = () => window.removeEventListener("beforeunload", warnPendingWrite);

  // htmx replaces the history on success. Keep the draft outside the swap
  // and keep an unsuccessful cancellation beside the plan it concerns.
  Alpine.data("bookingHistory", () => ({
    // History links have no native disabled state. Keep the fields editable
    // while htmx disables every action that would replace the same history.
    pending: false,
    started(event) {
      this.pending = true;
      if (event.detail.elt.matches("form")) {
        window.addEventListener("beforeunload", warnPendingWrite);
      }
    },
    destroy() { finishWrite(); },
    leaveEndedVisit(event) {
      // The reset response establishes that the old draft cannot be saved.
      // Let htmx navigate before its redirect encounters the draft warning.
      if (isVisitReset(event.detail.xhr)) {
        finishWrite();
        window.removeEventListener("beforeunload", warnBeforeLeaving);
      }
    },
    updated(event) {
      finishWrite();
      this.pending = false;
      const { requestConfig, successful, xhr } = event.detail;
      if (isVisitReset(xhr)) return;
      const source = requestConfig.elt;
      if (source.matches(".booking-pages a")) {
        // A receipt can only point into the page that contains its plan.
        if (successful) this.$el.querySelector("#booking-notice a")?.remove();
        // A shorter list can leave the new page behind the masthead.
        // Only follow an explicit page turn when focus left with its link.
        if (successful && document.activeElement === document.body) {
          const title = document.getElementById("booking-history-title");
          title.focus({ preventScroll: true });
          title.closest(".booking-card-heading").scrollIntoView({ block: "nearest", behavior: "instant" });
        }
        return;
      }
      if (!source.matches(".booking-cancel")) return;
      if (successful) this.$dispatch("plan-cancelled");
      const button = source.querySelector("button");
      const state = document.getElementById(button.getAttribute("aria-controls"));
      if (!successful) {
        button.textContent = "Retry cancellation";
        state.textContent = "Cancellation unconfirmed";
      }
      // Disabling the submit button for the request can leave focus on
      // the body. Do not take it from someone already editing another plan.
      if (document.activeElement === document.body) {
        (successful ? state : button)?.focus({ preventScroll: true });
      }
    },
  }));

  Alpine.data("bookingForm", () => ({
    init() { this.protectDraft(); },
    destroy() { window.removeEventListener("beforeunload", warnBeforeLeaving); },
    protectDraft() {
      const fields = this.$el.elements;
      // A matching active plan already holds these details. Only a request
      // for another copy or a fresh edit needs the leave warning.
      const copy = fields.separate_attempt;
      const saved = copy && !copy.checked && copy.value === fields.attempt.value;
      // A suggestion from the fleet or timetable isn't an edit. A failed
      // submission still has its day, session and the member's draft.
      const purpose = fields.purpose;
      const suggestion = purpose.hasAttribute("data-suggested") && purpose.value === purpose.defaultValue;
      if (!saved && (fields.day.value || fields.session.value || (!suggestion && purpose.value.trim()))) {
        window.addEventListener("beforeunload", warnBeforeLeaving);
      } else {
        window.removeEventListener("beforeunload", warnBeforeLeaving);
      }
    },
    submitting() {
      // A normal form POST leaves this page to save. HTMX stays on it.
      if (!window.htmx || !this.$el.hasAttribute("hx-post")) {
        window.removeEventListener("beforeunload", warnBeforeLeaving);
      }
    },
    clearPrompt() {
      const result = this.$el.querySelector("#booking-result");
      result.querySelectorAll("p, label, [name=separate_details]").forEach(node => node.remove());
    },
    cancelled() {
      // The matching plan may be the one just cancelled. Recheck on the
      // next save without clearing the fields or a different draft.
      const fields = this.$el.elements;
      const copy = fields.separate_attempt;
      if (copy && copy.value === fields.attempt.value) {
        this.clearPrompt();
        this.protectDraft();
      }
    },
    edited(event) {
      if (event.target.name !== "separate_attempt") this.clearPrompt();
      this.protectDraft();
      const receipt = this.$el.querySelector("#booking-notice[data-receipt]");
      if (receipt) receipt.textContent = "";
    },
    saved(event) {
      const form = this.$el;
      const { successful, requestConfig, elt, xhr } = event.detail;
      if (elt !== form || isVisitReset(xhr)) return;
      const result = form.querySelector("#booking-result");
      const fields = form.elements;
      const sent = requestConfig.formData;
      const current = ["day", "session", "purpose"].every(key => sent.get(key) === fields[key].value);
      if (!successful) {
        if (xhr.status === 422) {
          if (!current) {
            this.clearPrompt();
            result.querySelector("#booking-notice").textContent = "Your latest changes are still a draft.";
          }
          this.protectDraft();
        } else {
          // A failed response never confirms a save. Keep the same attempt
          // and draft. Only a short numeric Retry-After tells us how long.
          const notice = result.querySelector("#booking-notice");
          const delay = xhr.status === 503 ? xhr.getResponseHeader("Retry-After") : null;
          let message = "We could not confirm the save. Check your plans or try again.";
          if (/^[0-9]+$/.test(delay) && Number(delay) <= 3600) {
            const seconds = Number(delay);
            message = seconds <= 5
              ? "Please try again in a few seconds."
              : `Please try again in ${seconds} seconds.`;
          }
          notice.removeAttribute("data-receipt");
          notice.textContent = message;
        }
        return;
      }
      // A late reply must not clear a newer draft or its warning.
      if (!current) {
        const notice = result.querySelector("#booking-notice");
        notice.append(" Your latest changes are still a draft.");
        return;
      }
      fields.day.value = "";
      for (const option of fields.session) option.checked = false;
      fields.purpose.removeAttribute("data-suggested");
      fields.purpose.value = "";
      this.protectDraft();
    },
  }));

  // A dialog that asks before something that cannot be undone. A button
  // with x-on:click="ask" opens the <dialog x-ref="dialog"> inside the
  // component, and x-on:click="cancel" closes it. The confirming button is
  // an ordinary submit button in a form inside the dialog.
  Alpine.data("confirm", () => ({
    ask() { this.$refs.dialog.showModal(); },
    cancel() { this.$refs.dialog.close(); },
  }));
});

// The link snapshot works without scripts. A successful Club mail read
// replaces it in either direction, including on a return through history.
// The same review link stays in place. Register checks every choice again.
function showSailingTimes(taken) {
  const guidance = document.getElementById("session-guidance");
  if (!guidance) return;
  let allTaken = true;
  for (const option of document.querySelectorAll(".reservation-sessions a")) {
    const held = taken ? taken.has(option.href) : option.classList.contains("reservation-taken");
    if (!held) allTaken = false;
    const label = held ? (taken ? "Taken · Recheck" : "Was taken") : option.dataset.hours;
    const small = option.querySelector("small");
    if (small.textContent === label) continue;
    option.classList.toggle("reservation-taken", held);
    small.textContent = label;
    option.setAttribute("aria-label", (held ? label + " " : "Check ") + option.dataset.when);
  }
  const message = !taken ? "Times may be out of date. Pick a time to check." :
    allTaken ? "All sessions are taken." : "Register checks the time again before you confirm.";
  if (guidance.textContent !== message) guidance.textContent = message;
}
document.addEventListener("club:sessions", ({detail}) => showSailingTimes(new Set(detail)));
document.addEventListener("club:sessions-unavailable", () => showSailingTimes(null));
