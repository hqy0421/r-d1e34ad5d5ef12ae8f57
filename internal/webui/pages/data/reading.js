export const statusText = {
  covered: "按时",
  late: "超时",
  broken: "断开",
  missing: "未观察",
  unconfirmed: "待确认",
};

const faultText = {
  upstream_unobserved: "当前看不到上游输出",
  different_original: "上游来自其他原讲段",
  cyclic_reference: "交接形成循环",
  upstream_language_mismatch: "上游语种与接听方向不符",
  beyond_two_hops: "交接超过两跳",
  original_language_mismatch: "首跳与原讲语种不符",
  heard_before_ready: "在上游可听前接听",
  voiced_before_heard: "在接听前译出",
  direction_not_covered: "译台未许可该方向",
  unknown_booth: "档案没有该译台",
  outside_coverage: "译出未落在许可窗口",
};

export function faultLabel(fault) {
  return faultText[fault.code] ?? fault.code;
}

export function at(value) {
  return value === null || value === undefined ? "—" : value + " ms";
}

export function matchesResult(row, filter) {
  if ((filter.status && row.status !== filter.status) ||
      (filter.target && row.demand.target !== filter.target)) return false;
  if (!filter.search) return true;
  const terms = [row.origin.id, row.origin.speaker, row.demand.id, row.selected_id ?? ""];
  for (const item of row.candidates) {
    terms.push(item.id, item.confirmed ?? "");
    if (item.fault) terms.push(item.fault.code);
    for (const source of item.sources ?? []) {
      terms.push(source.parent_id);
      if (source.fault) terms.push(source.fault.code);
    }
  }
  return terms.some(term => term.toLowerCase().includes(filter.search.toLowerCase()));
}

function resultSignature(row) {
  return JSON.stringify({
    status: row.status,
    selected: row.selected_id ?? "",
    candidateIDs: row.candidates.map(item => [
      item.id, item.fault?.code, item.fault?.at_hop, item.fault?.related_id,
      item.confirmed ?? "", item.sources?.map(source => [source.parent_id, source.fault?.code]),
    ]),
  });
}

export function compareResults(earlier, current) {
  const old = new Map(earlier.results.map(item => [item.demand.id, item]));
  return current.results.map(now => {
    const then = old.get(now.demand.id);
    const changed = !then || resultSignature(then) !== resultSignature(now);
    return {now, then, changed};
  });
}

export function timeLabel(absolute) {
  const hours = Math.floor(absolute / 3600000);
  const minutes = Math.floor(absolute / 60000) % 60;
  const seconds = Math.floor(absolute / 1000) % 60;
  const milliseconds = absolute % 1000;
  return [hours, minutes, seconds].map(x => String(x).padStart(2, "0")).join(":") +
    "." + String(milliseconds).padStart(3, "0");
}

