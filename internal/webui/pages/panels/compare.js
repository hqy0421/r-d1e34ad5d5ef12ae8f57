import {desk} from "../data/api.js";
import {checkedInteger, byID, colored, element, useButton} from "../data/elements.js";
import {at, compareResults, statusText} from "../data/reading.js";

function compareCell(item) {
  const node = element("td");
  if (!item) {
    node.textContent = "不在当时的观察范围";
    return node;
  }
  node.append(colored(item.status, statusText[item.status]));
  if (item.selected_id) node.append(element("p", item.selected_id + " · " + at(item.elapsed_ms)));
  node.append(element("small", item.candidates.length + " 个候选"));
  return node;
}

function draw(rows, before, after) {
  const host = byID("compare-table");
  const table = element("table", null, "comparison");
  const header = element("thead");
  const titles = element("tr");
  titles.append(...["需求", at(before), at(after)].map(name => element("th", name)));
  header.append(titles);
  const body = element("tbody");
  body.append(...rows.slice(0, 150).map(entry => {
    const line = element("tr");
    const key = element("th", entry.now.demand.id);
    key.scope = "row";
    line.append(key, compareCell(entry.then), compareCell(entry.now));
    return line;
  }));
  table.append(header, body);
  host.replaceChildren(table);
  if (rows.length > 150) host.append(element("p", "当前显示前 150 项，可选择单个原讲段查看。"));
}

export function connectCompare(context) {
  const form = byID("compare-form");
  const status = byID("compare-status");
  let serial = 0;
  let previous = null;

  function update() {
    if (!previous) return;
    const rows = compareResults(previous.before, previous.after)
      .filter(row => !form.elements.changed.checked || row.changed);
    status.textContent = rows.length + " 项需求";
    draw(rows, previous.before.as_of_ms, previous.after.as_of_ms);
  }

  form.addEventListener("submit", event => {
    event.preventDefault();
    const control = form.querySelector("button");
    const attempt = ++serial;
    useButton(control, async () => {
      const state = context();
      const time = checkedInteger(form.elements.previous);
      if (time > state.report.as_of_ms) throw new Error("先前时点需小于或等于当前时点。");
      const answer = await desk(state.show, {...state.scope, at_ms: time});
      if (serial !== attempt || context().report !== state.report) return;
      previous = {before: answer.replay, after: state.report};
      update();
    }, reason => {status.textContent = reason;});
  });
  form.elements.changed.addEventListener("change", update);
  return function reset(report) {
    serial++;
    previous = null;
    byID("compare-table").replaceChildren();
    status.textContent = "";
    form.elements.previous.max = report.as_of_ms;
    if (!form.elements.previous.value || form.elements.previous.valueAsNumber > report.as_of_ms) {
      form.elements.previous.value = Math.max(0, report.as_of_ms - 1);
    }
  };
}

