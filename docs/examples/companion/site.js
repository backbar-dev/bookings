"use strict";

const bookingSlot = {
  date: "2026-12-13",
  resource: "Training dinghy 001",
  start: "13:00",
  end: "17:30",
};
const messages = [
  {
    id: "laser-inspection",
    sender: "Club office",
    subject: "Your request about Laser 4",
    time: "12 December, 11.08 am",
    body: "Your request about Laser 4 is waiting for inspection.",
  },
  {
    id: "dinghy-booking",
    sender: "Bookings",
    subject: `Your booking of ${bookingSlot.resource}`,
    time: "12 December, 10.42 am",
    body: `${bookingSlot.resource} is reserved for Sunday 13 December, ${bookingSlot.start}–${bookingSlot.end}. Check in at the boat shed before your session.\n\nSouth Bay Sailing Club`,
    plannerSlot: bookingSlot,
  },
];

const people = { alex: "Alex Morgan", jamie: "Jamie Chen" };
const unread = new Set(["dinghy-booking"]);
let selected = messages[0];
let linkedMessage = null;

const workspace = document.querySelector("#workspace");
const opener = document.querySelector("#visit");
const panel = document.querySelector("#inbox-panel");
const backToMessage = document.querySelector("#back-to-message");
const linkedContext = document.querySelector("#linked-slot-context");
const linkedDetails = document.querySelector("#linked-slot-details");
const persona = document.querySelector("#persona");
const mail = document.querySelector("#mail");
const railCount = document.querySelector("#rail-count");
const inboxCount = document.querySelector("#inbox-count");
const visitName = document.querySelector("#visit-name");

function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text) node.textContent = text;
  if (className) node.className = className;
  return node;
}

function drawMessage(card, message) {
  const fields = element("dl");
  for (const [label, value] of [
    ["From", message.sender],
    ["To", people.alex],
    ["Received", message.time],
  ]) {
    fields.append(element("dt", label), element("dd", value));
  }
  const body = element("p", message.body, "message-body");
  body.setAttribute("data-message-body", "");
  card.replaceChildren(element("h3", message.subject), fields, body);
  if (message.plannerSlot) {
    const view = element("button", "View in planner", "message-action");
    view.type = "button";
    view.addEventListener("click", () => showLinkedSlot(message));
    const note = element("p", "The planner shows the matching occupied time without booking names.", "message-note");
    card.append(view, note);
  }
}

function drawInbox() {
  const isAlex = persona.value === "alex";
  visitName.textContent = people[persona.value];
  updateUnreadCount(isAlex ? unread.size : 0);
  if (!isAlex) {
    mail.replaceChildren(element("p", "Jamie’s inbox is empty.", "empty"));
    return;
  }

  const status = element("p", "", "mail-status");
  status.setAttribute("role", "status");
  const rows = element("ul", "", "mail-list");
  rows.setAttribute("aria-label", "Messages");
  const card = element("article", "", "message");

  const controls = messages.map((message) => {
    const row = element("li");
    row.dataset.messageId = message.id;
    const button = element("button", "", "mail-row");
    button.type = "button";
    const title = element("span", message.subject, "mail-subject");
    const byline = element("span", "", "mail-byline");
    const marker = element("span", "New", "new-marker");
    byline.append(element("span", message.sender), marker);
    button.append(title, byline);
    row.append(button);
    rows.append(row);
    button.addEventListener("click", () => {
      selected = message;
      unread.delete(message.id);
      updateSelection();
    });
    return { message, button, marker };
  });

  function updateSelection() {
    const count = unread.size;
    updateUnreadCount(count);
    const summary = count === 1 ? "1 new message" : "No new messages";
    if (status.textContent !== summary) status.textContent = summary;
    for (const { message, button, marker } of controls) {
      marker.hidden = !unread.has(message.id);
      button.setAttribute("aria-pressed", String(message === selected));
    }
    drawMessage(card, selected);
  }

  mail.replaceChildren(status, rows, card);
  updateSelection();
}

function updateUnreadCount(count) {
  railCount.textContent = String(count);
  inboxCount.textContent = count === 1 ? "1 new message" : "No new messages";
}

function showDesk(open, restoreFocus = true) {
  panel.hidden = !open;
  workspace.classList.toggle("is-open", open);
  opener.setAttribute("aria-expanded", String(open));
  if (open) {
    drawInbox();
  } else if (restoreFocus) {
    opener.focus();
  }
}

opener.addEventListener("click", () => showDesk(panel.hidden));
persona.addEventListener("change", () => {
  selected = messages[0];
  clearLinkedSlot();
  drawInbox();
});
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && !panel.hidden && !event.defaultPrevented) {
    event.preventDefault();
    showDesk(false);
  }
});

const { days, week } = window.plannerFixture;
let dayIndex = days.findIndex((day) => day.date === week.Date);
const plannerDate = document.querySelector("#planner-date");
const slots = document.querySelector("#slots");
const previous = document.querySelector("#previous");
const next = document.querySelector("#next");
const weekButton = document.querySelector("#week");
const backToDay = document.querySelector("#back-to-day");
const dayControls = document.querySelector("#day-controls");
const weekHeading = document.querySelector("#week-heading");
const dayFormat = new Intl.DateTimeFormat("en-AU", {
  weekday: "long", month: "long", day: "numeric", timeZone: "Australia/Melbourne",
});

function dateHeading(date) {
  return dayFormat.format(new Date(date + "T00:00:00Z"));
}

function clearLinkedSlot() {
  linkedMessage = null;
  backToMessage.hidden = true;
  linkedContext.hidden = true;
  linkedDetails.textContent = "";
  const marked = slots.querySelector("[data-linked]");
  marked?.removeAttribute("data-linked");
  marked?.removeAttribute("tabindex");
  marked?.removeAttribute("aria-label");
}

function showDailyControls(daily) {
  weekHeading.hidden = daily;
  dayControls.hidden = !daily;
  backToDay.setAttribute("aria-pressed", String(daily));
  weekButton.setAttribute("aria-pressed", String(!daily));
}

function drawDay(date = days[dayIndex].date) {
  if (linkedMessage && linkedMessage.plannerSlot.date !== date) clearLinkedSlot();
  const linked = linkedMessage?.plannerSlot;
  let linkedRow = null;
  dayIndex = days.findIndex((day) => day.date === date);
  const day = days[dayIndex];
  showDailyControls(true);
  previous.disabled = dayIndex === 0;
  next.disabled = dayIndex === days.length - 1;
  plannerDate.textContent = dateHeading(day.date);
  slots.className = "slot-grid";
  slots.replaceChildren(...day.rows.map((resource) => {
    const card = element("section", "", "slot-card");
    const list = element("ul");
    for (const slot of resource.Slots) {
      const range = `${slot.Start}–${slot.End}`;
      const row = element("li");
      Object.assign(row.dataset, {
        slot: "",
        date: day.date,
        resource: resource.Name,
        start: slot.Start,
        end: slot.End,
        state: slot.State,
      });
      row.append(
        element("span", range),
        element("span", slot.State, `slot-state ${slot.State.toLowerCase()}`),
      );
      if (linked && resource.Name === linked.resource && slot.Start === linked.start &&
          slot.End === linked.end && slot.State === "Occupied") {
        row.dataset.linked = "";
        linkedRow = row;
      }
      list.append(row);
    }
    card.append(element("h3", resource.Name), list);
    return card;
  }));
  return linkedRow;
}

function drawWeek() {
  showDailyControls(false);
  plannerDate.textContent = week.Heading;
  const linked = linkedMessage?.plannerSlot;
  slots.className = "week-grid";
  slots.replaceChildren(...week.Days.map((day) => {
    const card = element("section", "", "slot-card week-card");
    const heading = element("h3");
    const dayButton = element("button", day.Label);
    dayButton.type = "button";
    if (day.Date === days[dayIndex].date) dayButton.setAttribute("aria-current", "date");
    dayButton.addEventListener("click", () => {
      drawDay(day.Date);
      plannerDate.focus();
    });
    heading.append(dayButton);
    card.append(heading);
    for (const resource of day.Resources) {
      const summary = element("div", "", "week-summary");
      Object.assign(summary.dataset, {
        weekSummary: "",
        date: day.Date,
        resource: resource.Name,
      });
      if (day.Date === linked?.date && resource.Name === linked.resource) summary.dataset.linked = "";
      summary.append(element("strong", resource.Name));
      if (resource.Ranges?.length) {
        for (const range of resource.Ranges) summary.append(element("span", range, "week-range"));
      } else {
        summary.append(element("span", resource.Status, "week-status"));
      }
      card.append(summary);
    }
    return card;
  }));
  weekButton.focus();
}

function showLinkedSlot(message) {
  const booking = message.plannerSlot;
  linkedMessage = message;
  const target = drawDay(booking.date);
  if (!target) {
    clearLinkedSlot();
    return;
  }
  showDesk(false, false);
  linkedDetails.replaceChildren(
    element("span", dateHeading(booking.date)),
    element("span", booking.resource),
    element("span", `${booking.start}–${booking.end}`, "linked-slot-time"),
    element("span", "Occupied"),
  );
  linkedContext.hidden = false;
  backToMessage.hidden = false;
  target.tabIndex = -1;
  const { resource, start, end, state } = target.dataset;
  target.setAttribute("aria-label", `${resource}, ${dateHeading(booking.date)}, ${start}–${end}, ${state}`);
  target.focus();
}

plannerDate.tabIndex = -1;
previous.addEventListener("click", () => {
  drawDay(days[dayIndex - 1].date);
  if (previous.disabled) plannerDate.focus();
});
next.addEventListener("click", () => {
  drawDay(days[dayIndex + 1].date);
  if (next.disabled) plannerDate.focus();
});
weekButton.addEventListener("click", drawWeek);
backToDay.addEventListener("click", () => {
  drawDay();
  backToDay.focus();
});
backToMessage.addEventListener("click", () => {
  selected = linkedMessage;
  clearLinkedSlot();
  showDesk(true);
  mail.querySelector(".message-action")?.focus();
});
drawDay();
