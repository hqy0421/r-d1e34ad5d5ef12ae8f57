import {at, faultLabel, matchesResult, statusText} from "../data/reading.js";
import {bindDefinition, button, byID, colored, element, options} from "../data/elements.js";

export function paintOrigins(model, scope, choose) {
  const host = byID("origins");
  const buttons = model.segments.map(item => {
    const origin = item.origin;
    const selector = button("", () => choose(origin.id));
    selector.className = "origin";
    selector.setAttribute("aria-pressed", String(scope.segment === origin.id));
    selector.append(
      element("strong", origin.id),
      element("span", origin.speaker + " · " + origin.language),
      element("small", item.observed ? at(origin.at_ms) + " · " + item.demand_count + " 个需求" : "尚未到发言起点"),
    );
    return selector;
  });
  host.replaceChildren(...buttons);
}

export function paintTotals(overview) {
  const host = byID("totals");
  host.replaceChildren(...Object.keys(statusText).map(code => {
    const fragment = element("div", null, "counter " + code);
    fragment.append(element("span", statusText[code]), element("strong", overview.counts[code]));
    return fragment;
  }));
}

function statusChip(status) {
  return colored(status, statusText[status] ?? status);
}

function renderHop(step, i, chooseTime) {
  const block = element("li", null, "hop");
  const timing = element("dl");
  bindDefinition(timing, [
    ["译台", step.booth],
    ["许可窗", step.window_id],
    ["上游可听 / 本台接听", at(step.ready_ms) + " / " + at(step.heard_ms)],
    ["等待 / 听译", at(step.wait_ms) + " / " + at(step.work_ms)],
  ]);
  const when = button(at(step.voiced_ms) + " 译出", () => chooseTime(step.voiced_ms));
  when.className = "time-link";
  block.append(element("strong", (i + 1) + ". " + step.id + " · " + step.from + " → " + step.to), timing, when);
  return block;
}

function faultLine(fault) {
  const detail = (fault.at_hop ? " · 断在 " + fault.at_hop : "") +
    (fault.related_id ? " · 关联 " + fault.related_id : "");
  return element("p", faultLabel(fault) + detail, "fault");
}

function renderSource(item, source, confirm) {
  const row = element("li", null, "source");
  row.append(element("strong", source.parent_id));
  if (source.fault) {
    row.append(element("p", "接不上 · " + faultLabel(source.fault) +
      (source.fault.at_hop ? " · 断在 " + source.fault.at_hop : "") +
      (source.fault.related_id ? " · 关联 " + source.fault.related_id : ""), "fault"));
  } else {
    row.append(element("p", "接得上 · 原讲至输出 " + at(source.elapsed_ms)));
  }
  if (item.confirmed === source.parent_id) {
    row.append(element("span", "已确认", "status confirmed"));
  } else {
    const pick = button("确认此听源", () => confirm(item.id, source.parent_id, pick));
    pick.className = "soft";
    row.append(pick);
  }
  return row;
}

function renderCandidate(item, selected, chooseTime, confirm) {
  const row = element("li", null, "candidate");
  const title = element("strong", item.id);
  const choice = button(at(item.voiced_ms), () => chooseTime(item.voiced_ms));
  choice.className = "time-link";
  row.append(title, choice);
  if (item.fault) {
    row.append(faultLine(item.fault));
  } else if (item.elapsed_ms !== null && item.elapsed_ms !== undefined) {
    row.append(element("p", (selected ? "采用" : "可用") + " · 原讲至输出 " + at(item.elapsed_ms)));
  }
  if (item.sources?.length) {
    if (!item.confirmed) {
      row.append(element("p", "暂记 " + item.sources.length + " 个听源，工作人员确认其一后才计为译通。", "pending"));
    }
    const list = element("ul", null, "sources");
    list.append(...item.sources.map(source => renderSource(item, source, confirm)));
    row.append(list);
  }
  return row;
}

function renderResult(item, chooseTime, chooseNote, confirm) {
  const view = element("article", null, "result");
  view.dataset.demand = item.demand.id;
  const heading = element("div", null, "result-heading");
  heading.append(element("h3", item.origin.id + " · " + item.origin.language + " → " + item.demand.target), statusChip(item.status));
  view.append(heading);
  const labels = element("dl", null, "result-key");
  bindDefinition(labels, [
    ["需求", item.demand.id],
    ["时限", at(item.demand.budget_ms)],
    ["总用时", at(item.elapsed_ms)],
  ]);
  view.append(labels);
  if (item.chain?.length) {
    const list = element("ol", null, "hops");
    list.append(...item.chain.map((step, i) => renderHop(step, i, chooseTime)));
    view.append(list);
  }
  const candidates = element("details");
  candidates.append(element("summary", "实际候选（" + item.candidates.length + "）"));
  if (item.candidates.length) {
    const list = element("ul", null, "candidates");
    list.append(...item.candidates.map(row => renderCandidate(row, row.id === item.selected_id, chooseTime, confirm)));
    candidates.append(list);
  } else {
    candidates.append(element("p", "截止当前时点未观察到此目标语的译出。"));
  }
  const action = button("记一条复核事项", () => chooseNote(item.demand.id));
  action.className = "soft";
  view.append(candidates, action);
  return view;
}

export function paintResults(report, filter, chooseTime, chooseNote, confirm) {
  const host = byID("results");
  const shown = report.results.filter(item => matchesResult(item, filter));
  byID("result-count").textContent = "显示 " + shown.length + " / " + report.results.length + " 项";
  host.replaceChildren(...shown.slice(0, 80).map(item => renderResult(item, chooseTime, chooseNote, confirm)));
  if (!shown.length) host.append(element("p", "这个范围没有匹配的需求。", "empty"));
  if (shown.length > 80) host.append(element("p", "页面显示前 80 项。请缩小范围或查看当前列表的简报。", "empty"));
}

export function fillFilters(report) {
  const source = byID("filters").elements.target;
  const targets = [...new Set(report.results.map(item => item.demand.target))].sort();
  options(source, [["", "全部目标语"], ...targets.map(id => [id, id])], source.value);
}

