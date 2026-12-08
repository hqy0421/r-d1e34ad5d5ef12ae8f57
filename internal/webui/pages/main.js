import {briefingLink, confirmSource, desk, reviewCSVLink, showList, sourceLink, timeline} from "./data/api.js";
import {byID, checkedInteger, element, options, useButton} from "./data/elements.js";
import {timeLabel} from "./data/reading.js";
import {connectCompare} from "./panels/compare.js";
import {connectImport} from "./panels/importer.js";
import {connectJournal} from "./panels/journal.js";
import {fillFilters, paintOrigins, paintResults, paintTotals} from "./panels/review.js";
import {paintTimeline} from "./panels/timeline.js";

let current = {show: "", scope: {}, report: null, confirmations: null};
let panel = "review-panel";
let reloadSequence = 0;
let trackSequence = 0;
const status = message => {byID("messages").textContent = message;};
const context = () => current;
const scopeForm = byID("scope");
const viewportForm = byID("viewport");
const journal = connectJournal(context, visitNote, status);
const resetCompare = connectCompare(context);
const selection = byID("shows");

function filterValues() {
  const form = byID("filters").elements;
  return {
    status: form.status.value,
    target: form.target.value,
    search: form.search.value.trim(),
  };
}

function setPanel(name) {
  panel = name;
  for (const tab of byID("views").querySelectorAll("button")) {
    const visible = tab.dataset.panel === name;
    const region = byID(tab.dataset.panel);
    region.hidden = !visible;
    if (visible) tab.setAttribute("aria-current", "true");
    else tab.removeAttribute("aria-current");
  }
  if (name === "timeline-panel") refreshTimeline().catch(error => status(error.message));
  if (name === "journal-panel") journal.reload().catch(error => status(error.message));
}

function updateResults() {
  const filter = filterValues();
  paintResults(current.report, filter, leap, openNote, confirm);
  const selected = {segment: current.scope.segment, at_ms: current.report.as_of_ms};
  byID("evidence-link").href = sourceLink(current.show, selected);
  byID("briefing-link").href = briefingLink(current.show, selected, filter);
  byID("desk-csv").href = reviewCSVLink(current.show, selected, filter);
}

async function confirm(handoffID, parentID, control) {
  await useButton(control, async () => {
    try {
      await confirmSource(current.show, {
        version: current.confirmations?.version ?? 0,
        handoff_id: handoffID,
        parent_id: parentID,
      });
    } catch (error) {
      if (error.status !== 409) throw error;
      await load(current.show, current.scope);
      throw new Error("确认记录已在别处更新，页面已刷新，请核对后重试。");
    }
    await load(current.show, current.scope);
    status("听源确认已保存。");
  }, status);
}

async function refreshTimeline() {
  if (!current.report) return;
  const fields = viewportForm.elements;
  const attempt = ++trackSequence;
  const report = current.report;
  const range = {
    before_ms: checkedInteger(fields.before_ms),
    after_ms: checkedInteger(fields.after_ms),
    booth: fields.booth.value.trim(),
  };
  const payload = await timeline(current.show, current.scope, range);
  if (attempt === trackSequence && current.report === report) paintTimeline(payload);
}

function paint(data) {
  const report = data.replay;
  const originOptions = data.overview.segments.map(row => [row.origin.id, row.origin.id + " · " + row.origin.language]);
  options(scopeForm.elements.segment, [["", "全场"], ...originOptions], current.scope.segment ?? "");
  scopeForm.elements.moment.value = report.as_of_ms;
  byID("clock-readout").value = timeLabel(report.as_of_ms);
  byID("fingerprint").textContent = data.snapshot_sha256;
  scopeForm.hidden = false;
  byID("clock").hidden = false;
  byID("workbench").hidden = false;
  paintOrigins(data.overview, current.scope, chooseSegment);
  paintTotals(data.overview);
  fillFilters(report);
  updateResults();
  journal.prepare(report);
  resetCompare(report);
}

async function load(show, scope) {
  if (!show) return;
  const attempt = ++reloadSequence;
  try {
    const answer = await desk(show, scope);
    if (attempt !== reloadSequence) return;
    current = {show, scope, report: answer.replay, confirmations: answer.confirmations};
    selection.value = show;
    paint(answer);
    status("");
    if (panel === "timeline-panel") {
      await refreshTimeline();
    } else if (panel === "journal-panel") {
      await journal.reload();
    }
  } catch (error) {
    if (attempt === reloadSequence) {
      if (current.show) selection.value = current.show;
      status(error.message);
    }
  }
}

async function list(preferred) {
  const IDs = await showList();
  if (!IDs.length) {
    selection.replaceChildren(element("option", "暂无场次"));
    selection.disabled = true;
    byID("workbench").hidden = true;
    byID("clock").hidden = true;
    scopeForm.hidden = true;
    return;
  }
  selection.disabled = false;
  const active = preferred && IDs.includes(preferred) ? preferred : IDs[0];
  options(selection, IDs.map(id => [id, id]), active);
  await load(active, active === current.show ? current.scope : {});
}

function chooseSegment(segment) {
  load(current.show, {...current.scope, segment});
}

function leap(atMS) {
  return load(current.show, {...current.scope, at_ms: atMS});
}

function openNote(id) {
  setPanel("journal-panel");
  journal.prepare(current.report, id);
  byID("note-form").elements.text.focus();
}

async function visitNote(link) {
  await load(current.show, {segment: link.segment_id, at_ms: link.at_ms});
  setPanel("review-panel");
  byID("filters").reset();
  updateResults();
  const result = Array.from(byID("results").children).find(node => node.dataset.demand === link.demand_id);
  result?.scrollIntoView({block: "nearest"});
}

scopeForm.addEventListener("submit", event => {
  event.preventDefault();
  try {
    load(current.show, {
      segment: scopeForm.elements.segment.value,
      at_ms: checkedInteger(scopeForm.elements.moment),
    });
  } catch (error) {
    status(error.message);
  }
});
byID("latest").addEventListener("click", () => load(current.show, {segment: scopeForm.elements.segment.value}));
selection.addEventListener("change", () => load(selection.value, {}));
byID("refresh").addEventListener("click", event => useButton(event.currentTarget, () => list(current.show), status));
byID("filters").addEventListener("input", updateResults);
byID("filters").addEventListener("submit", event => event.preventDefault());
viewportForm.addEventListener("submit", event => {
  event.preventDefault();
  useButton(viewportForm.querySelector("button"), refreshTimeline, status);
});
for (const tab of byID("views").querySelectorAll("button")) {
  tab.addEventListener("click", () => setPanel(tab.dataset.panel));
}
connectImport(list);
list().catch(error => status(error.message));

