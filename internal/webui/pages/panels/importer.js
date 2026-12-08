import {inspectFile, publishFile} from "../data/api.js";
import {byID, useButton} from "../data/elements.js";

const maxFile = 2 * 1024 * 1024;

export function connectImport(activate) {
  const input = byID("input-file");
  const checker = byID("check-file");
  const publish = byID("publish");
  const outcome = byID("import-check");
  let inspected;
  let generation = 0;
  const say = text => {outcome.textContent = text;};
  input.addEventListener("change", () => {
    generation++;
    publish.disabled = true;
    inspected = null;
    say("");
  });
  checker.addEventListener("click", () => useButton(checker, async () => {
    const file = input.files[0];
    if (!file || file.size > maxFile) throw new Error("请选择不超过 2 MiB 的场次 JSON。");
    const turn = ++generation;
    publish.disabled = true;
    inspected = null;
    const raw = await file.text();
    const info = await inspectFile(raw);
    if (turn !== generation) return;
    say(info.id + " · " + info.segments + " 个原讲段 · " + info.demands + " 项译语需求 · " +
      info.windows + " 个许可窗口 · " + info.handoffs + " 次交接" + (info.existing ? " · 已发布" : " · 可以发布"));
    inspected = {info, raw};
    publish.disabled = Boolean(info.existing);
  }, say));
  publish.addEventListener("click", async () => {
    if (publish.disabled || !inspected || inspected.info.existing) return;
    const current = inspected;
    await useButton(publish, async () => {
      const created = await publishFile(current.raw);
      if (current === inspected) inspected.info.existing = true;
      say("场次 " + created.id + " 已发布。");
      await activate(created.id);
    }, say);
    publish.disabled = !inspected || Boolean(inspected.info.existing);
  });
}

