<script lang="ts">
  import { tick, onMount, getContext } from "svelte";
  import {
    api,
    clock,
    link,
    types,
    type Analyze,
    type Job,
    type Marker,
    type Phrase,
    type Rule,
  } from "./api";
  import {
    blankProfile,
    copyProfile,
    convert,
    loadProfiles,
    presets,
  } from "./profiles.svelte";
  import RuleList from "./RuleList.svelte";
  type Entry = {
    id: number;
    resolved: boolean;
    child: number;
    turn: {
      batch?: boolean;
      question: string;
      model: string;
      answer: string;
      read: number;
      total: number;
      evidence?: Phrase[];
      changes?: { index: number; before?: Marker; after?: Marker }[];
      rule?: Rule;
      start?: number;
      end?: number;
      target?: number;
    };
  };
  let {
    job,
    language,
    selected,
    target,
    close,
    openAnalysis,
  }: {
    job: Job;
    language: string[];
    selected?: Marker;
    target: number;
    close: () => void;
    openAnalysis: (id: number) => Promise<void>;
  } = $props();
  const analyze = getContext<Analyze>("analyze");
  let history = $state<Entry[]>([]),
    text = $state(""),
    model = $state(""),
    busy = $state(false),
    err = $state(""),
    range = $state(false),
    start = $state("00:00:00"),
    end = $state("00:05:00");
  let log: HTMLDivElement, question: HTMLTextAreaElement;
  let pending = $state<{ prompt: string; model: string; start: number }>();
  let elapsed = $state(0);
  $effect(() => {
    const request = pending;
    if (!request) return;
    const timer = window.setInterval(() => {
      elapsed = Math.floor((performance.now() - request.start) / 1000);
    }, 1000);
    return () => window.clearInterval(timer);
  });
  let batchDialog: HTMLDialogElement;
  let replacements = $state(""),
    batchError = $state("");
  async function previewBatch() {
    if (busy) return;
    batchError = "";
    busy = true;
    try {
      const pairs = replacements
        .split(/\r?\n/)
        .filter((line) => line.trim())
        .map((line) => {
          const parts = line.split(/\s*(?:→|=>|->|=)\s*/);
          if (parts.length !== 2 || !parts[0].trim() || !parts[1].trim())
            throw Error("每行輸入一組原文與正確寫法，中間用 → 或 = 分隔");
          return { from: parts[0].trim(), to: parts[1].trim() };
        });
      await api("jobs/" + job.id + "/corrections", { replacements: pairs });
      await load();
      batchDialog.close();
      replacements = "";
    } catch (e) {
      batchError = (e as Error).message;
    } finally {
      busy = false;
    }
  }
  let path = $derived("jobs/" + job.id + "/chat");
  let chosen = $derived(
    model ||
      (language.includes(job.models?.llm ?? "")
        ? job.models?.llm
        : language[0]) ||
      "",
  );
  let ruleDialog: HTMLDialogElement;
  let rules = $state<Rule[]>([]),
    presetID = $state(0),
    newName = $state(""),
    saveError = $state("");
  async function load() {
    history = await api<Entry[]>(path);
    await tick();
    if (log) {
      const last = log.querySelectorAll<HTMLElement>(".mine");
      const item = last[last.length - 1];
      if (item) log.scrollTop = item.offsetTop - 14;
    }
  }
  onMount(() => {
    load().catch((e) => (err = e.message));
    question.focus({ preventScroll: true });
  });
  function parse(s: string) {
    if (!/^(?:\d+:)?[0-5]?\d:[0-5]\d$/.test(s.trim()))
      throw Error("請輸入 HH:MM:SS 或 MM:SS");
    return s
      .trim()
      .split(":")
      .reduce((sum, v) => sum * 60 + Number(v), 0);
  }
  export function setRange(from?: number, to?: number) {
    range = from != null && to != null;
    if (from != null && to != null) {
      start = clock(from);
      end = clock(Math.ceil(to));
    }
    question?.focus({ preventScroll: true });
  }
  async function send(polish = false) {
    if (!chosen || busy || (polish ? !target || range : !text.trim())) return;
    busy = true;
    err = "";
    try {
      elapsed = 0;
      pending = {
        prompt: polish ? "潤飾這段的標題與摘要" : text.trim(),
        model: chosen,
        start: performance.now(),
      };
      void tick().then(() => {
        if (log && pending) log.scrollTop = log.scrollHeight;
      });
      await api(path, {
        question: polish ? "" : text.trim(),
        polish,
        model: chosen,
        target: range ? 0 : target,
        ...(range ? { start: parse(start), end: parse(end) } : {}),
      });
      pending = undefined;
      if (!polish) text = "";
      await load();
    } catch (e) {
      err = (e as Error).message;
    } finally {
      pending = undefined;
      busy = false;
    }
  }
  async function resolve(id: number, action: "apply" | "discard") {
    busy = true;
    err = "";
    try {
      const child = await api<number>(path + "/" + id, { action });
      await load();
      if (child) await openAnalysis(child);
    } catch (e) {
      err = (e as Error).message;
    } finally {
      busy = false;
    }
  }
  function useRule(rule: Rule) {
    const p = {
      ...blankProfile(),
      name: rule.name,
      rules: [{ ...rule }],
      highlights: false,
      chapters: false,
    };
    analyze(job.version, {
      ...job,
      models: { asr: "", ai: true, llm: chosen, profile: p },
    });
  }
  async function saveRule(rule: Rule) {
    try {
      await loadProfiles();
      presetID = 0;
      newName = rule.name;
      rules = [{ ...rule }];
      saveError = "";
      ruleDialog.showModal();
    } catch (e) {
      err = (e as Error).message;
    }
  }
  let notice = $state("");
  async function save() {
    busy = true;
    saveError = "";
    try {
      const source = presets.items.find((p) => p.id === presetID);
      const p = source
        ? copyProfile(source)
        : {
            ...blankProfile(),
            name: newName,
            rules: [],
            highlights: false,
            chapters: false,
          };
      p.rules = [...(p.rules ?? convert(p)), ...rules];
      await api("profiles", p);
      await loadProfiles();
      ruleDialog.close();
      notice = "已儲存至「" + p.name + "」";
    } catch (e) {
      saveError = (e as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<section class="assistant panel" aria-label="對話分析">
  <div class="heading">
    <div>
      <h2>對話分析</h2>
      <small>A{job.id} · 引用逐字稿 T{job.version}</small>
    </div>
    <button
      class="link"
      disabled={busy}
      onclick={() => {
        batchError = "";
        batchDialog.showModal();
      }}
    >
      批次修正
    </button>
    <button class="link" aria-label="關閉對話" onclick={close}>收合 ✕</button>
  </div>
  <div class="messages" bind:this={log}>
    {#each history as entry (entry.id)}
      {@render exchange(entry)}
    {:else}
      {#if !pending}
        <h3>想再確認哪個片段？</h3>
        <p>
          打開事件即可帶入原句，或指定時間範圍。長片會先選取相關段落，找遍整場可將問題整理成規則。
        </p>
        {#each ["找出觀眾代班的線索，並整理成擷取規則", "這段為什麼值得剪成短片？", "幫我合併內容相近的章節，先列出修改建議"] as prompt}
          <button
            class="idea"
            onclick={() => {
              text = prompt;
              question.focus();
            }}
          >
            {prompt}
          </button>
        {/each}
      {/if}
    {/each}
    {#if pending}
      <div class="mine">{pending.prompt}</div>
      <div class="waiting" role="status">
        <span aria-hidden="true" class="spinner"></span>
        <span>{pending.model} 思考中…</span>
        <small aria-hidden="true">{elapsed} 秒</small>
        {#if elapsed >= 30}<small>仍在等待模型回覆，請勿重複送出。</small>{/if}
      </div>
    {/if}
  </div>
  <div class="compose">
    <div class="options">
      <select
        aria-label="對話模型"
        value={chosen}
        onchange={(e) => (model = e.currentTarget.value)}
        disabled={busy}
      >
        {#each language as name}<option value={name}>
            {name}
          </option>{:else}<option value="">沒有可用的文字模型</option>{/each}
      </select>
      <button
        class="link"
        aria-pressed={range}
        onclick={() => (range = !range)}
      >
        {range ? "取消範圍" : "指定時間"}
      </button>
    </div>
    {#if range}
      <div class="options">
        <input aria-label="起始時間" bind:value={start} /> 至
        <input aria-label="結束時間" bind:value={end} />
      </div>
    {:else if selected}<div class="focus">
        引用 {clock(selected.at)} · {selected.title || selected.text}
        <div class="polish">
          <button
            type="button"
            disabled={busy || !chosen || !target}
            onclick={() => send(true)}
          >
            潤飾標題與摘要
          </button>
          <small>先預覽草稿，時間點不變</small>
        </div>
      </div>
    {:else}<small>從事件與逐字稿中尋找相關原句</small>{/if}
    <textarea
      rows="3"
      aria-label="輸入問題"
      placeholder="詢問內容或描述想修改的地方…"
      bind:value={text}
      bind:this={question}
      disabled={busy}
      onkeydown={(e) => {
        if (e.key === "Enter" && !e.isComposing && (e.ctrlKey || e.metaKey)) {
          e.preventDefault();
          void send();
        }
      }}></textarea>
    {#if err}<p role="alert">{err}</p>{/if}
    {#if notice}<small role="status">{notice}</small>{/if}
    <div class="send">
      <small>共用對話 · 修改需確認</small><button
        class="primary"
        disabled={!chosen || !text.trim() || busy}
        onclick={() => send()}
      >
        {busy ? "處理中…" : "送出 ↑"}
      </button>
    </div>
  </div>
</section>
{#snippet exchange({ turn, id, resolved, child }: Entry)}
  <div class="mine">{turn.question}</div>
  <small>
    {turn.model}{#if !turn.batch}
      · 參考 {turn.read} / {turn.total} 句{turn.start != null
        ? " · " + clock(turn.start) + "–" + clock(turn.end!)
        : turn.target
          ? " · 事件 #" + turn.target
          : ""}{/if}
  </small>
  {#if turn.changes?.length && !resolved}<div class="tag">
      尚未套用 · 原版本未變更
    </div>{/if}
  <div class="reply">{turn.answer}</div>
  {#each turn.evidence ?? [] as line}
    <div class="evidence">
      {#if job.vid}<a
          href={link(job.vid, line.at)}
          target="_blank"
          rel="noreferrer"
        >
          {clock(line.at)} ↗
        </a>{:else}{clock(line.at)}{/if}
      {line.text}
    </div>
  {/each}
  {#if turn.changes?.length}
    <div class="proposal">
      <details open={turn.changes.length <= 3}>
        <summary>修改草稿 · {turn.changes.length} 筆 · 展開比對</summary>
        {#each turn.changes as ch}
          <div class="diff">
            <b>
              {!ch.before ? "新增" : ch.after ? "修改" : "移除"} · {types[
                (ch.after ?? ch.before)!.type
              ]}
            </b>
            {#if ch.before}<del>{@render mark(ch.before)}</del>{/if}
            {#if ch.after}{@render mark(ch.after)}{/if}
          </div>
        {/each}
      </details>
      {#if child}<a href={"#events/" + child}>查看修訂版本 A{child} →</a>
      {:else if resolved}<small>草稿已關閉</small>
      {:else}
        <small>
          只套用這份草稿，從 A{job.id} 另存新版。請在新版接續修改，確認後按「設為定稿」。
        </small>
        <div class="actions">
          <button
            disabled={busy}
            class="primary"
            onclick={() => resolve(id, "apply")}
          >
            套用並另存版本
          </button><button
            disabled={busy}
            onclick={() => resolve(id, "discard")}
          >
            捨棄
          </button>
        </div>
      {/if}
    </div>
  {/if}
  {#if turn.rule}
    <div class="proposal">
      <strong>擷取規則 · {turn.rule.name}</strong>
      <p>{turn.rule.prompt}</p>
      <div class="actions">
        <button onclick={() => useRule(turn.rule!)}>
          用這條規則分析全片
        </button><button onclick={() => saveRule(turn.rule!)}>
          存入設定檔
        </button>
      </div>
    </div>
  {/if}
{/snippet}
{#snippet mark(m: Marker)}
  <div>{clock(m.at)} · {m.title || m.text}</div>
  {#if m.summary}<div>{m.summary}</div>{/if}
  {#if m.reason}<div>{m.reason}</div>{/if}
  {#if m.excerpt && m.type !== "chapter"}<small>
      回看 {clock(m.excerpt.start)} – {clock(m.excerpt.end)}
    </small>{/if}
{/snippet}
<dialog bind:this={batchDialog} aria-label="批次修正">
  <div class="heading">
    <h2>批次修正 A{job.id}</h2>
    <button class="link" onclick={() => batchDialog.close()}>取消</button>
  </div>
  <p>
    每行一組，用 → 或 =
    分隔。會逐字比對整份分析的標題、摘要與收錄原因，區分大小寫。原句和逐字稿維持原樣。
  </p>
  <label>
    修正清單<textarea
      rows="6"
      placeholder={"原文 → 正確寫法\n小名 = 小明"}
      bind:value={replacements}
      disabled={busy}></textarea>
  </label>
  {#if batchError}<p role="alert">{batchError}</p>{/if}
  <button
    class="primary"
    disabled={busy || !replacements.trim()}
    onclick={previewBatch}
  >
    預覽修正
  </button>
</dialog>
<dialog bind:this={ruleDialog} aria-label="儲存對話規則">
  <div class="heading">
    <h2>儲存擷取規則</h2>
    <button class="link" onclick={() => ruleDialog.close()}>取消</button>
  </div>
  <label>
    目的設定檔<select bind:value={presetID}>
      <option value={0}>
        建立新設定檔
      </option>{#each presets.items.filter((p) => !p.builtin) as p}<option
          value={p.id}
        >
          加入 {p.name}
        </option>{/each}
    </select>
  </label>
  {#if !presetID}<label>
      設定檔名稱<input bind:value={newName} />
    </label>{:else}<small>
      會加入共用設定檔，舊版指令會轉為可編輯規則。已排程的分析不受影響。
    </small>{/if}
  <RuleList bind:rules />
  {#if saveError}<p role="alert">{saveError}</p>{/if}
  <button class="primary" disabled={busy || !rules.length} onclick={save}>
    確認儲存規則
  </button>
</dialog>

<style>
  .waiting {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    color: var(--accent);
    padding: 10px 0;
  }
  .spinner {
    display: inline-block;
    width: 15px;
    height: 15px;
    border-radius: 50%;
    border: 2px solid #d9d2fa;
    border-top-color: var(--accent);
    animation: spin 0.85s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .spinner {
      animation: none;
    }
  }
  .proposal summary {
    color: var(--accent);
    cursor: pointer;
    font-weight: 650;
    margin-bottom: 10px;
  }
  dialog textarea {
    width: 100%;
    display: block;
    margin: 8px 0 12px;
    padding: 10px;
    font: inherit;
    border-radius: 8px;
    border: 1px solid var(--border);
  }

  .assistant {
    display: flex;
    flex-direction: column;
    position: sticky;
    top: 14px;
    height: min(820px, calc(100dvh - 28px));
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  .heading {
    padding: 14px 16px;
  }
  .messages {
    position: relative;
    overflow: auto;
    padding: 16px;
    flex: 1;
    min-height: 0;
  }
  h3 {
    font-size: 16px;
    margin: 8px 0;
  }
  .messages p {
    color: var(--muted);
    margin: 8px 0 14px;
  }
  .idea {
    width: 100%;
    white-space: normal;
    text-align: left;
    justify-content: flex-start;
    margin: 7px 0;
    font-weight: 500;
  }
  .mine {
    background: #f0ecff;
    color: #44279f;
    border-radius: 12px 12px 2px 12px;
    padding: 10px 13px;
    margin: 18px 0 10px auto;
    width: fit-content;
    max-width: 92%;
    white-space: pre-wrap;
  }
  .mine:first-child {
    margin-top: 0;
  }
  .reply {
    white-space: pre-wrap;
    line-height: 1.7;
    margin: 6px 0 10px;
  }
  .evidence {
    padding: 5px 10px;
    border-left: 3px solid #c8bcff;
    margin: 4px 0;
    color: #4b5671;
    font-size: 13px;
  }
  a {
    color: var(--accent);
    font-weight: 600;
  }
  .proposal {
    background: #f6f7fb;
    padding: 12px;
    margin-top: 12px;
    border-radius: 12px;
  }
  .actions {
    margin-top: 8px;
    gap: 6px;
  }
  .diff {
    padding: 9px 0;
    border-bottom: 1px solid var(--border);
    margin-bottom: 6px;
    font-size: 13px;
  }
  del {
    color: var(--muted);
  }
  .compose {
    border-top: 1px solid var(--border);
    padding: 12px 15px;
  }
  .options,
  .send {
    display: flex;
    align-items: center;
    gap: 8px;
    justify-content: space-between;
    margin-bottom: 7px;
  }
  select,
  input {
    font-size: 13px;
    min-width: 0;
    padding: 6px 8px;
    flex: 1;
    border: 1px solid var(--border);
    border-radius: 7px;
  }
  .options button {
    font-size: 13px;
  }
  .polish {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: 6px;
  }
  .polish button {
    min-height: 30px;
    font-size: 13px;
    padding: 5px 9px;
  }
  .focus {
    color: var(--accent);
    font-size: 13px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  textarea {
    display: block;
    border: 1px solid var(--border);
    padding: 10px;
    margin: 7px 0;
    font: inherit;
    width: 100%;
    border-radius: 10px;
    resize: vertical;
  }
  .send {
    margin: 0;
  }
  .send button {
    padding: 7px 14px;
  }
  [role="alert"] {
    color: #ac302b;
  }
  dialog select {
    display: block;
    width: 100%;
  }
  dialog .primary {
    margin-top: 14px;
  }
  @media (max-width: 930px) {
    .assistant {
      position: fixed;
      inset: auto 0 0 auto;
      height: 94dvh;
      width: min(440px, 100%);
      z-index: 5;
      box-shadow: 0 0 0 100vw #19204055;
      border-radius: 16px 16px 0 0;
    }
  }
</style>
