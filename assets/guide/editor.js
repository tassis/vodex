// The original articles are immutable. Source indices refer to their order
// in this export, including articles that share a timestamp.
function setupEditor(original, sections, reveal) {
  const byId = (id) => document.getElementById(id);
  const editor = byId("editor");
  const list = byId("draft-list");
  const rows = byId("draft-rows");
  const preview = byId("comment");
  const output = byId("output");
  const narrow = matchMedia("(max-width: 960px)");
  const saved = byId("draft-data").textContent;
  let draft = saved
    ? JSON.parse(saved)
    : { items: [], intro: "", outro: "", grouped: false };
  const undo = [];
  const sources = [];
  const merging = new Set();
  let mergeMode = false;
  let dirty = false;
  let catalogY = 0;

  function clock(seconds) {
    return [
      Math.floor(seconds / 3600),
      Math.floor(seconds / 60) % 60,
      seconds % 60,
    ]
      .map((n) => String(n).padStart(2, "0"))
      .join(":");
  }

  function seconds(time) {
    const parts = time.trim().split(":");
    if (
      parts.length < 2 ||
      parts.length > 3 ||
      !/^\d{1,5}$/.test(parts[0]) ||
      parts.slice(1).some((n) => !/^\d{1,2}$/.test(n) || Number(n) > 59)
    )
      return Infinity;
    return parts.reduce((n, v) => 60 * n + Number(v), 0);
  }

  function showEditor(open) {
    if (narrow.matches && open && editor.hidden) catalogY = scrollY;
    editor.hidden = !open;
    document.body.classList.toggle("editing", open);
    byId("close-editor").textContent = narrow.matches ? "返回清單" : "收合草稿";
    if (narrow.matches) scrollTo(0, open ? 0 : catalogY);
  }
  byId("open-editor").onclick = () => showEditor(true);
  byId("close-editor").onclick = byId("browse").onclick = () =>
    showEditor(false);
  narrow.addEventListener("change", () => showEditor(!narrow.matches));

  function markDirty() {
    dirty = true;
    byId("save-state").textContent =
      "尚未另存 · 關閉前請另存 HTML，保留原始清單與草稿。";
  }

  function checkpoint() {
    undo.push(JSON.stringify(draft));
    if (undo.length > 30) undo.shift();
    byId("undo").disabled = false;
    markDirty();
  }

  byId("undo").onclick = () => {
    draft = JSON.parse(undo.pop());
    markDirty();
    render();
  };
  window.addEventListener("beforeunload", (e) => {
    if (dirty) {
      e.preventDefault();
      e.returnValue = true;
    }
  });

  function itemFrom(source) {
    return {
      sources: source ? [source.id] : [],
      time: source?.time || "",
      title: source?.title || "",
      category: source?.category || "",
      notes: source?.notes || "",
      include: false,
    };
  }

  function remove(item) {
    draft.items.splice(draft.items.indexOf(item), 1);
  }

  for (const group of sections) {
    const section = group.section.getAttribute("aria-label");
    for (const { element } of group.rows) {
      const label = document.createElement("label");
      label.className = "pick";
      const box = document.createElement("input");
      box.type = "checkbox";
      const source = {
        id: sources.length,
        element,
        group,
        box,
        section,
        title: element.querySelector("h3").textContent.trim(),
        time: clock(Number(element.dataset.start)),
        focus: element.dataset.focus,
        category: element.querySelector(".badge")?.textContent || section,
        notes: element.querySelector(".body > p")?.textContent || "",
      };
      sources.push(source);
      box.setAttribute(
        "aria-label",
        "收錄 " + source.time + " " + source.title,
      );
      label.append(box);
      element.prepend(label);
      box.onchange = () => {
        checkpoint();
        if (box.checked) {
          const added = itemFrom(source);
          draft.items.push(added);
          if (!narrow.matches) showEditor(true);
          render(added);
        } else {
          remove(draft.items.find((x) => x.sources.includes(source.id)));
          render();
        }
      };
    }
  }

  function check(item, row) {
    const invalidTime = !Number.isFinite(seconds(item.time));
    const emptyTitle = !item.title.trim();
    row.querySelector(".timestamp").setAttribute("aria-invalid", invalidTime);
    row.querySelector(".title").setAttribute("aria-invalid", emptyTitle);
    const error = row.querySelector(".issue");
    error.hidden = !(invalidTime || emptyTitle);
    error.textContent = invalidTime
      ? "時間請用 01:25 或 01:23:45。"
      : "請填寫留言標題。";
    return error.hidden;
  }

  function categories() {
    const options = new Set([
      ...sources.map((s) => s.category),
      ...draft.items.map((x) => x.category.trim()),
    ]);
    byId("categories").replaceChildren(
      ...Array.from(options)
        .filter(Boolean)
        .map((name) => new Option(name, name)),
    );
  }

  // Sort on time commit, not on each keystroke.
  function sort() {
    draft.items.sort((a, b) => seconds(a.time) - seconds(b.time));
  }

  // Keep one undo step per text edit, even for IME composition.
  function bindField(input, model, key, changed) {
    const attr = input.type === "checkbox" ? "checked" : "value";
    input[attr] = model[key];
    let started = false;
    input.oninput = () => {
      if (!started || attr === "checked") checkpoint();
      started = true;
      model[key] = input[attr];
      changed();
    };
    input.onblur = () => {
      started = false;
    };
  }

  function makeRow(item) {
    const row = byId("draft-row").content.firstElementChild.cloneNode(true);
    const find = (selector) => row.querySelector(selector);
    const source = sources[item.sources[0]];
    const link = find(".source");
    link.textContent = source
      ? (item.sources.length > 1
          ? "合併 " + item.sources.length + " 段"
          : source.section) +
        " · " +
        source.time +
        " ↗"
      : "手動新增";
    link.disabled = !source;
    if (source)
      link.onclick = () => {
        if (narrow.matches) showEditor(false);
        reveal(source.group);
        source.element.scrollIntoView({ block: "center" });
        source.box.focus({ preventScroll: true });
      };
    find(".remove").onclick = () => {
      checkpoint();
      remove(item);
      render();
    };
    find(".merge-pick input").onchange = (e) => {
      if (e.target.checked) merging.add(item);
      else merging.delete(item);
      updateMerge();
    };

    const time = find(".timestamp");
    const title = find(".title");
    const field = (input, key) =>
      bindField(input, item, key, () => check(item, row));
    field(time, "time");
    field(title, "title");
    field(find(".category"), "category");
    field(find(".notes"), "notes");
    field(find(".include"), "include");
    find(".category").onchange = categories;

    function setTime(value) {
      if (!Number.isFinite(seconds(value))) return;
      const before = draft.items.indexOf(item);
      item.time = time.value = clock(seconds(value));
      sort();
      const after = draft.items.indexOf(item);
      if (after !== before) {
        rows.insertBefore(
          row,
          rows.children[after + (after > before ? 1 : 0)] || null,
        );
      }
      check(item, row);
    }
    time.onchange = () => setTime(time.value);
    find(".defaults").hidden = !source;
    if (source) {
      find(".start").textContent = "起點 " + source.time;
      find(".start").onclick = () => {
        checkpoint();
        setTime(source.time);
      };
      find(".focus-time").hidden =
        !source.focus || source.focus === source.time;
      find(".focus-time").textContent = "發言 " + source.focus;
      find(".focus-time").onclick = () => {
        checkpoint();
        setTime(source.focus);
      };
      find(".restore").onclick = () => {
        checkpoint();
        item.title = title.value = source.title;
        check(item, row);
      };
    }
    check(item, row);
    return row;
  }

  function render(focusItem) {
    sort();
    const selected = new Map();
    for (const item of draft.items) {
      for (const id of item.sources) selected.set(id, item);
    }
    for (const s of sources) {
      const item = selected.get(s.id);
      s.box.checked = !!item;
      s.box.disabled = item?.sources.length > 1;
      s.box.parentElement.title = s.box.disabled
        ? "已合併，請在留言草稿移除整筆或復原合併"
        : "加入或移出留言草稿";
    }
    const n = draft.items.length;
    for (const badge of document.querySelectorAll(".draft-count"))
      badge.textContent = n;
    byId("draft-empty").hidden = n > 0;
    byId("undo").disabled = !undo.length;
    byId("preview").disabled = !n;
    byId("merge").disabled = n < 2;
    rows.replaceChildren(...draft.items.map(makeRow));
    categories();
    mergeMode = false;
    merging.clear();
    updateMerge();
    if (focusItem) {
      const row = rows.children[draft.items.indexOf(focusItem)];
      if (!focusItem.sources.length) row.querySelector(".timestamp").focus();
      else
        list.scrollTop = row.offsetTop - list.clientHeight + row.offsetHeight;
    }
  }

  byId("add").onclick = () => {
    checkpoint();
    const item = itemFrom();
    draft.items.push(item);
    render(item);
  };

  function updateMerge() {
    const button = byId("merge");
    button.setAttribute("aria-pressed", String(mergeMode));
    button.textContent = !mergeMode
      ? "合併片段"
      : merging.size < 2
        ? "取消合併"
        : "合併 " + merging.size + " 筆";
    for (const pick of rows.querySelectorAll(".merge-pick"))
      pick.hidden = !mergeMode;
  }
  byId("merge").onclick = () => {
    if (merging.size < 2) {
      mergeMode = !mergeMode;
      merging.clear();
      for (const box of rows.querySelectorAll(".merge-pick input"))
        box.checked = false;
      updateMerge();
      return;
    }
    checkpoint();
    const items = draft.items.filter((item) => merging.has(item));
    const first = items[0];
    first.sources = items.flatMap((x) => x.sources);
    first.title = items
      .map((x) => x.title.trim())
      .filter(Boolean)
      .join("、");
    // Never publish an unchecked summary when merging into an annotated row.
    const annotated = items.filter((x) => x.include);
    first.notes = (annotated.length ? annotated : items)
      .map((x) => x.notes.trim())
      .filter(Boolean)
      .join("\n");
    first.include = annotated.length > 0;
    for (const item of items.slice(1)) remove(item);
    render(first);
  };

  function compose() {
    const groups = new Map();
    for (const item of draft.items) {
      const key = draft.grouped ? item.category.trim() || "其他" : "";
      if (!groups.has(key)) groups.set(key, []);
      let line = item.time + " " + item.title.trim();
      if (item.include && item.notes.trim()) line += "\n" + item.notes.trim();
      groups.get(key).push(line);
    }
    const blocks = Array.from(groups, ([name, lines]) =>
      [name, ...lines].filter(Boolean).join("\n"),
    );
    output.value = [draft.intro.trim(), ...blocks, draft.outro.trim()]
      .filter(Boolean)
      .join("\n\n");
    byId("copy-state").textContent =
      draft.items.length + " 筆 · " + output.value.length + " 字";
  }
  byId("preview").onclick = () => {
    for (const [i, item] of draft.items.entries()) {
      const row = rows.children[i];
      if (!check(item, row)) {
        row.querySelector('[aria-invalid="true"]').focus();
        return;
      }
    }
    for (const key of ["intro", "outro", "grouped"]) {
      bindField(byId(key), draft, key, compose);
    }
    compose();
    preview.showModal();
  };
  byId("close-preview").onclick = () => preview.close();
  byId("copy").onclick = async () => {
    try {
      await navigator.clipboard.writeText(output.value);
    } catch {
      output.focus();
      output.select();
      if (!document.execCommand?.("copy")) {
        byId("copy-state").textContent = "已選取留言，請手動複製。";
        return;
      }
    }
    byId("copy-state").textContent = "已複製留言";
  };
  byId("save").onclick = () => {
    // Only replace inert text. HTML serialization escapes draft markup and
    // leaves the original hashed script and static article links untouched.
    original.querySelector("#draft-data").textContent = JSON.stringify(draft);
    const file = new Blob(["<!doctype html>\n", original.outerHTML], {
      type: "text/html;charset=utf-8",
    });
    const link = document.createElement("a");
    link.href = URL.createObjectURL(file);
    link.download = "vodex-A" + document.body.dataset.analysis + "-draft.html";
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 30000);
    dirty = false;
    byId("save-state").textContent =
      "已產生新版 HTML，請開啟下載的檔案繼續編輯。";
  };
  render();
  showEditor(!narrow.matches);
}
