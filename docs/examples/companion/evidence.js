"use strict";

const { days, week } = window.plannerFixture;
const date = "2026-12-13";
const resource = "Training dinghy 001";
const day = days.find(day => day.date === date);
const slots = day.rows.find(row => row.Name === resource).Slots;
const summary = week.Days.find(day => day.Date === date).Resources.find(row => row.Name === resource);
const table = document.querySelector("#daily-evidence");

for (const { Start, End, State } of slots) {
  const row = table.insertRow();
  row.setAttribute("role", "row");
  for (const value of [`${Start}–${End}`, State]) {
    const cell = row.insertCell();
    cell.setAttribute("role", "cell");
    cell.textContent = value;
  }
}

const freeTimes = summary.Ranges?.join(", ") || summary.Status;
document.querySelector("#weekly-evidence").textContent = `The weekly planner shows Sunday’s free time for this dinghy as ${freeTimes}.`;
