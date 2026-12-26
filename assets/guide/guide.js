// The document works as a static index even when scripting is disabled.
(() => {
  // Save from the original static index, never from a filtered or edited DOM.
  const original = document.documentElement.cloneNode(true);
  const bar = document.querySelector(".bar");
  const tabs = Array.from(bar.querySelectorAll(".tabs button"));
  const search = bar.querySelector("input");
  const hours = bar.querySelector("select");
  const density = document.getElementById("density");
  const normalize = (s) => s.normalize("NFKC").toLowerCase().trim();
  const sections = tabs.map((button) => {
    const section = document.getElementById(
      button.getAttribute("aria-controls"),
    );
    const rows = Array.from(section.querySelectorAll("article"), (element) => ({
      element,
      hour: Math.floor(Number(element.dataset.start) / 3600),
      text: normalize(element.textContent),
    }));
    return { section, button, rows };
  });
  let active;
  function filter() {
    const query = normalize(search.value);
    let count = 0;
    for (const row of active.rows) {
      row.element.hidden =
        (hours.value !== "" && row.hour !== Number(hours.value)) ||
        !row.text.includes(query);
      if (!row.element.hidden) count++;
    }
    active.section.hidden = count === 0;
    document.getElementById("empty").hidden = count > 0;
    document.getElementById("count").textContent =
      count + " / " + active.rows.length + " 筆";
    if (!bar.hidden && bar.getBoundingClientRect().top <= 0)
      document.getElementById("catalog").scrollIntoView();
  }
  function show(group) {
    active = group;
    for (const item of sections) {
      item.button.setAttribute("aria-pressed", String(item === active));
      item.section.hidden = item !== active;
      item.section.querySelector("h2").hidden = true;
    }
    const available = new Set(active.rows.map((r) => r.hour));
    hours.length = 1;
    for (const hour of available) {
      const hh = String(hour).padStart(2, "0");
      hours.add(new Option(hh + ":00 – " + hh + ":59", String(hour)));
    }
    hours.hidden = available.size <= 1;
    hours.value = "";
    filter();
  }
  for (const item of sections)
    item.button.addEventListener("click", () => show(item));
  search.addEventListener("input", filter);
  hours.addEventListener("change", filter);
  density.addEventListener("click", () => {
    const compact = document.body.classList.toggle("compact");
    density.setAttribute("aria-pressed", String(compact));
    density.textContent = compact ? "顯示摘要" : "只看標題";
  });
  document.getElementById("reset").addEventListener("click", () => {
    hours.value = search.value = "";
    filter();
    search.focus();
  });
  setupEditor(original, sections, (section) => {
    search.value = "";
    show(section);
  });
  show(sections[0]);
  bar.hidden = false;
})();
