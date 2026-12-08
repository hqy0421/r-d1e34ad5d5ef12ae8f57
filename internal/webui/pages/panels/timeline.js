import {at} from "../data/reading.js";
import {bindDefinition, byID, element} from "../data/elements.js";

const ns = "http://www.w3.org/2000/svg";
const chart = {left: 152, right: 930, top: 66};
const laneHeight = 66;

function image(name, attrs, title) {
  const node = document.createElementNS(ns, name);
  for (const [key, value] of Object.entries(attrs)) node.setAttribute(key, value);
  if (title) {
    const label = document.createElementNS(ns, "title");
    label.textContent = title;
    node.append(label);
  }
  return node;
}

function label(x, y, text, style = "") {
  const node = image("text", {x, y, class: style});
  node.textContent = text;
  return node;
}

function lens(bounds) {
  const total = Math.max(1, bounds.end_ms - bounds.start_ms);
  return value => chart.left + (chart.right - chart.left) *
    (Math.max(bounds.start_ms, Math.min(bounds.end_ms, value)) - bounds.start_ms) / total;
}

function axis(svg, bounds, point, full) {
  const ticks = new Set([0, 1, 2, 3, 4].map(i =>
    bounds.start_ms + Math.round((bounds.end_ms - bounds.start_ms) * i / 4)));
  for (const value of ticks) {
    const x = point(value);
    svg.append(
      image("path", {d: "M" + x + ",29 V" + (full - 12), class: "tick"}),
      label(x, 21, at(value), "tick-text"),
    );
  }
}

function bindPoint(node, key, title, focus) {
  node.dataset.id = key;
  node.setAttribute("role", "button");
  node.setAttribute("tabindex", "0");
  node.setAttribute("aria-label", title);
  node.addEventListener("click", focus);
  node.addEventListener("keydown", event => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      focus();
    }
  });
}

function card(title, values) {
  const section = byID("track-detail");
  section.hidden = false;
  byID("track-heading").textContent = title;
  bindDefinition(byID("track-values"), values);
}

function trackRow(svg, track, index, point) {
  const y = chart.top + laneHeight * index;
  svg.append(
    image("rect", {x: 0, y: y - 20, width: 960, height: laneHeight, class: index % 2 ? "track-even" : "track-odd"}),
    label(10, y + 13, track.booth, "booth-label"),
  );
  for (const win of track.windows) {
    const start = point(win.start_ms);
    const end = point(win.end_ms);
    const range = image("rect", {x: start, y: y - 8, width: Math.max(2, end - start), height: 20, rx: 4, class: "permit"}, win.id);
    bindPoint(range, win.id, "许可窗 " + win.id, () => card("许可窗 " + win.id, [
      ["译台", win.booth], ["语向", win.from + " → " + win.to],
      ["开始", at(win.start_ms)], ["结束（不含）", at(win.end_ms)],
    ]));
    svg.append(range);
  }
  for (const hop of track.handoffs) {
    const heard = point(hop.heard_ms);
    const done = point(hop.voiced_ms);
    const group = image("g", {class: "handoff"}, hop.id);
    group.append(
      image("line", {x1: heard, x2: done, y1: y + 27, y2: y + 27}),
      image("circle", {cx: done, cy: y + 27, r: 5}),
    );
    bindPoint(group, hop.id, "交接 " + hop.id, () => {
      svg.querySelector("[data-selected]")?.removeAttribute("data-selected");
      group.setAttribute("data-selected", "true");
      const source = hop.parent_id ??
        (hop.parent_ids?.length ? "暂记候选 " + hop.parent_ids.join("、") : "原讲");
      card("交接 " + hop.id, [
        ["原讲段", hop.segment_id], ["译台", hop.booth], ["语向", hop.from + " → " + hop.to],
        ["开始接听", at(hop.heard_ms)], ["译出", at(hop.voiced_ms)], ["听源", source],
      ]);
    });
    svg.append(group);
  }
}

export function paintTimeline(graph) {
  const host = byID("timeline");
  byID("track-detail").hidden = true;
  const total = Math.max(110, chart.top + graph.tracks.length * laneHeight + 16);
  const point = lens(graph.bounds);
  const svg = image("svg", {
    viewBox: "0 0 960 " + total,
    role: "group",
    "aria-label": "口译交接按译台的时间轴",
    class: "clock-chart",
  });
  graph.tracks.forEach((track, index) => trackRow(svg, track, index, point));
  axis(svg, graph.bounds, point, total);
  for (const origin of graph.origins) {
    const x = point(origin.at_ms);
    svg.append(image("path", {d: "M" + x + ",33 l-5,9 h10 z", class: "origin-mark"}, origin.id + " · " + at(origin.at_ms)));
  }
  const focus = point(graph.focus_ms);
  svg.append(image("line", {x1: focus, x2: focus, y1: 28, y2: total - 9, class: "marker"}));
  host.replaceChildren(svg);
  byID("timeline-note").textContent = graph.clipped ? "当前显示 24 个译台，可选一个译台精确查看。" :
    graph.tracks.length ? graph.tracks.length + " 个译台有记录。" : "这个范围没有许可窗或已观察交接。";
  if (!graph.tracks.length) host.append(element("p", "可以放宽时间范围或清空译台筛选。", "empty"));
}

