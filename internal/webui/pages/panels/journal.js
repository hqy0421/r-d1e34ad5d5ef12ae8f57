import {addNote, readNotes, setNote} from "../data/api.js";
import {at, statusText} from "../data/reading.js";
import {button, byID, colored, element, options, useButton} from "../data/elements.js";

const topics = {timing: "时序", source: "听源", operator: "译台记录"};

function entry(item, visit, change) {
  const card = element("article", null, "journal-entry");
  const heading = element("div", null, "journal-header");
  heading.append(
    element("strong", topics[item.topic] ?? item.topic),
    colored(item.state, item.state === "resolved" ? "已复核" : "待复核"),
  );
  const link = button(item.evidence.demand_id + " · " + at(item.evidence.at_ms), () => visit(item.evidence));
  link.className = "time-link";
  const toggle = button(item.state === "resolved" ? "重新列为待复核" : "标为已复核", () => change(item, toggle));
  toggle.className = "soft";
  card.append(heading, link,
    element("p", "记录时状态：" + (statusText[item.evidence.status] ?? item.evidence.status), "muted"),
    element("p", item.text, "journal-text"),
    toggle,
  );
  return card;
}

export function connectJournal(context, visit, status) {
  const form = byID("note-form");
  const host = byID("notes");
  let record = {version: 0, items: []};
  let active = "";
  let generation = 0;

  function render() {
    const filter = byID("notes-filter").value;
    const ordered = record.items.filter(item => !filter || item.state === filter).toReversed();
    host.replaceChildren(...ordered.map(item => entry(item, visit, toggle)));
    if (!ordered.length) host.append(element("p", "暂无此状态的复核事项。", "empty"));
  }

  async function reload() {
    const show = context().show;
    if (!show) return;
    const current = ++generation;
    const latest = await readNotes(show);
    if (context().show !== show || current !== generation) return;
    active = show;
    record = latest;
    render();
  }

  async function update(action, ok) {
    try {
      const show = context().show;
      if (!active || show !== active) throw new Error("请重读场次复核事项后重试。");
      const current = ++generation;
      const next = await action(show);
      if (active !== show || current !== generation) return;
      record = next;
      render();
      ok();
    } catch (error) {
      if (error.status === 409) {
        await reload();
        status("别处更新了复核事项，已重读列表。请核对后再操作。");
      } else {
        throw error;
      }
    }
  }

  async function toggle(note, control) {
    const state = note.state === "resolved" ? "open" : "resolved";
    await useButton(control, () => update(
      show => setNote(show, note.id, {version: record.version, state}),
      () => status("复核状态已保存。"),
    ), status);
  }

  function prepare(report, id) {
    const select = form.elements.demand;
    options(select, report.results.map(row => [row.demand.id, row.demand.id + " · " + row.origin.id + " → " + row.demand.target]),
      id ?? select.value);
    form.querySelector("button[type=submit]").disabled = !select.options.length;
  }

  form.addEventListener("submit", event => {
    event.preventDefault();
    const fields = form.elements;
    const control = form.querySelector("button[type=submit]");
    useButton(control, async () => {
      const atMS = context().report?.as_of_ms;
      if (atMS === undefined || !fields.demand.value) throw new Error("请先回放所需的原讲段。");
      const payload = {
        version: record.version,
        demand_id: fields.demand.value,
        at_ms: atMS,
        topic: fields.topic.value,
        text: fields.text.value,
      };
      await update(show => addNote(show, payload), () => {
        fields.text.value = "";
        status("复核事项已保存。");
      });
    }, status);
  });
  byID("notes-refresh").addEventListener("click", event => useButton(event.currentTarget, reload, status));
  byID("notes-filter").addEventListener("change", render);

  return {prepare, reload};
}

