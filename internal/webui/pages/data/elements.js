export const byID = id => document.getElementById(id);

export function element(name, text, css) {
  const node = document.createElement(name);
  if (text !== undefined && text !== null) node.textContent = text;
  if (css) node.className = css;
  return node;
}

export function button(text, action) {
  const node = element("button", text);
  node.type = "button";
  node.addEventListener("click", action);
  return node;
}

export function option(value, label) {
  const node = element("option", label);
  node.value = value;
  return node;
}

export function options(select, rows, wanted) {
  select.replaceChildren(...rows.map(([value, label]) => option(value, label)));
  if (rows.some(([value]) => value === wanted)) select.value = wanted;
}

export function colored(status, label) {
  return element("span", label, "status " + status);
}

export function bindDefinition(list, values) {
  list.replaceChildren(...values.flatMap(([label, value]) => [
    element("dt", label),
    element("dd", value),
  ]));
}

export function busy(control, active) {
  control.disabled = active;
  if (active) control.setAttribute("aria-busy", "true");
  else control.removeAttribute("aria-busy");
}

export async function useButton(control, action, fail) {
  busy(control, true);
  try {
    await action();
  } catch (error) {
    fail(error.message);
  } finally {
    busy(control, false);
  }
}

export function checkedInteger(input) {
  if (!input.reportValidity() || !Number.isSafeInteger(input.valueAsNumber)) {
    throw new Error("请填写场次时钟内的整数毫秒。");
  }
  return input.valueAsNumber;
}

