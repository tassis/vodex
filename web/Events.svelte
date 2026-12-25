<script lang="ts">
  import { tick, onMount } from "svelte";
  import type { Snippet } from "svelte";
  import ContextRange from "./ContextRange.svelte";
  import {
    api,
    clock,
    time,
    link,
    types,
    type Marker,
    type Pane,
    type Job,
    type Phrase,
  } from "./api";
  let {
    job,
    pane,
    items,
    targetAt,
    track,
    discuss,
    chapters,
    ready,
    duration,
    children,
  }: {
    job: Job;
    pane: Pane;
    items: Marker[];
    targetAt?: number;
    track: (second?: number, m?: Marker) => void;
    discuss?: () => void;
    chapters: Marker[];
    ready: number;
    duration: number;
    children: Snippet;
  } = $props();
  let choice = $state<Marker>();
  onMount(() => {
    if (targetAt == null || !items.length) return;
    const second = targetAt;
    const exact = items.find(
      (m) =>
        m.at === second ||
        (m.excerpt && m.excerpt.start <= second && m.excerpt.end > second),
    );
    if (exact) void show(exact);
    else track(second);
  });
  let index = $derived(
    items.findIndex((m) => m.at === choice?.at && m.text === choice?.text),
  );
  let current = $derived(items[index]);
  let related = $derived.by(() => {
    const m = current;
    if (!m || m.type === "chapter") return [];
    const start = Math.min(m.at, m.excerpt?.start ?? m.at),
      end = Math.max(m.at, m.excerpt?.end ?? m.at);
    return chapters.filter(
      (ch) =>
        (ch.excerpt?.start ?? ch.at) <= end &&
        (ch.excerpt?.end ?? ch.at) > start,
    );
  });
  let selected = $derived(current?.at);
  let lines = $state<Phrase[]>([]),
    loading = $state(false),
    err = $state("");
  let before = $state(3),
    after = $state(2);
  let jobID = $derived(job.id);
  let first = $derived(Math.max(0, (selected ?? 0) - 60 * before));
  let last = $derived(
    Math.min(duration, ready * 300, (selected ?? 0) + 60 * after),
  );
  let panel: HTMLDivElement;
  let words = $state<HTMLDivElement>();
  let target = $derived.by(() => {
    if (!current) return -1;
    let found = -1;
    for (let i = 0; i < lines.length; i++) {
      if (lines[i].at > current.at) break;
      if (current.text.includes(lines[i].text)) found = i;
    }
    if (found >= 0) return found;
    for (let i = lines.length - 1; i >= 0; i--)
      if (lines[i].at <= current.at) return i;
    return -1;
  });
  function focusLine() {
    const line = words?.querySelector<HTMLElement>(".spoken");
    if (line && words)
      words.scrollTop = line.offsetTop - words.clientHeight * 0.42;
  }
  async function show(m: Marker) {
    const rules =
      job.models?.profile?.rules?.filter((r) => m.tags?.includes(r.name)) ?? [];
    before = rules.length
      ? Math.max(...rules.map((r) => r.before))
      : (job.models?.before ?? 3);
    after = rules.length
      ? Math.max(...rules.map((r) => r.after))
      : (job.models?.after ?? 2);
    choice = m;
    track(m.at, m);
    await tick();
    panel?.scrollIntoView({ block: "start" });
  }
  async function back() {
    const i = index;
    choice = undefined;
    track();
    await tick();
    const card = panel?.querySelectorAll<HTMLButtonElement>(".eventOpen")[i];
    card?.focus({ preventScroll: true });
    card?.scrollIntoView({ block: "nearest" });
  }
  $effect(() => {
    const from = first,
      to = last,
      id = jobID,
      at = selected;
    if (at === undefined || !ready) return;
    const lo = Math.max(0, Math.floor(from / 300) - 1),
      hi = Math.min(ready - 1, Math.floor(to / 300));
    let active = true;
    loading = true;
    err = "";
    lines = [];
    Promise.all(
      Array.from({ length: Math.max(0, hi - lo + 1) }, (_, i) =>
        api<Phrase[]>("jobs/" + id + "/segments/" + (i + lo)),
      ),
    )
      .then(async (pages) => {
        if (!active) return;
        const data = pages.flat();
        lines = data.filter(
          (l, i) =>
            l.at <= to &&
            ((l.end ?? l.at) >= from ||
              (l.at <= at && at < (data[i + 1]?.at ?? Infinity))),
        );
        loading = false;
        await tick();
        if (active) focusLine();
      })
      .catch((e) => {
        if (active) {
          err = e.message;
          loading = false;
        }
      });
    return () => {
      active = false;
    };
  });
</script>

{#snippet tags(m: Marker)}
  {#if m.tags?.length}
    <span class="tags">
      {#each m.tags as tag}<span
          class="tag"
          data-color={job.models?.profile?.rules?.find((r) => r.name === tag)
            ?.color}
        >
          {tag}
        </span>{/each}
    </span>
  {:else}
    <span class={"badge " + m.type}>
      {m.type === "chapter" ? "章節" : m.category || types[m.type]}{m.pending
        ? " · 待 AI 判讀"
        : ""}
    </span>
  {/if}
{/snippet}
<div bind:this={panel}>
  {#if current}
    <div class="tools">
      <button class="link" onclick={back}>
        ← {pane === "highlight" || pane === "chapter"
          ? types[pane]
          : "事件清單"}
      </button>
      <div class="actions">
        {#if discuss}<button class="link" onclick={discuss}>
            帶入對話
          </button>{/if}
        <button disabled={index === 0} onclick={() => show(items[index - 1])}>
          上一筆
        </button>
        <small>{index + 1} / {items.length}</small>
        <button
          disabled={index >= items.length - 1}
          onclick={() => show(items[index + 1])}
        >
          下一筆
        </button>
      </div>
    </div>
    <div class="details">
      <div class="label">
        {@render tags(current)}
        · {current.pending ? "等待判讀" : "發言時間"}
        {time(current)}
      </div>
      {#if current.title}
        <h3>{current.title}</h3>
        <p>
          {#if current.type === "chapter"}<small>章節開頭原句</small>
          {/if}「{current.text}」
        </p>
      {:else}<h3>「{current.text}」</h3>{/if}
      {#if current.reason}<p class="summary">
          <b>收錄原因</b>{current.reason}
        </p>{/if}
      {#each related as ch}
        <details class="chapter-note">
          <summary>所屬章節 · {clock(ch.at)}　{ch.title}</summary>
          <p>{ch.summary}</p>
          {#if job.vid}<a
              class="action"
              target="_blank"
              rel="noreferrer"
              href={link(job.vid, ch.excerpt?.start ?? ch.at)}
            >
              從章節起點播放 ↗
            </a>{/if}
        </details>
      {/each}
      {#if current.summary}
        <p class="summary">
          <b>
            {current.type === "chapter" ? "章節摘要" : "AI 情境摘要"}
          </b>{current.summary}
        </p>
        {#if !current.excerpt}<small>
            回看範圍待確認，請對照下方逐字稿。
          </small>{/if}
      {:else if !current.pending}
        <small>
          {job.models?.ai || !job.models
            ? "此筆沒有情境摘要，可切換模型重新判讀。"
            : "關鍵字模式只顯示原文。"}
        </small>
      {/if}
      {#if current.excerpt}
        <p class="range">
          {pane === "chapter" ? "章節範圍" : "AI 建議回看"}　{clock(
            current.excerpt.start,
          )} – {clock(current.excerpt.end)}
        </p>
      {/if}
      {#if job.vid}
        <div class="watch">
          {#if current.excerpt}<a
              class="play"
              target="_blank"
              rel="noreferrer"
              href={link(job.vid, current.excerpt.start)}
            >
              ▶ {pane === "chapter" ? "從章節起點播放" : "從事件起點播放"}
            </a>
          {:else}<a
              class="play"
              target="_blank"
              rel="noreferrer"
              href={link(job.vid, first)}
            >
              ▶ 從前文播放
            </a>{/if}
          <a target="_blank" rel="noreferrer" href={link(job.vid, current.at)}>
            跳到發言 ↗
          </a>
        </div>
      {/if}
      <ContextRange bind:before bind:after label="閱讀範圍" />
      <div class="row">
        <small>
          {clock(first)} – {clock(last)}
          {last === ready * 300 && last < duration ? "· 後續轉錄中" : ""}
        </small><button class="link" onclick={focusLine}>定位發言</button>
      </div>
    </div>
    <div class="words" bind:this={words}>
      {#if loading}<div class="empty">載入前後文…</div>
      {:else if err}<div class="empty">{err}</div>
      {:else}
        {#each lines as line, i}
          <div
            class={[
              "line",
              {
                spoken: i === target,
                excerpt:
                  current.excerpt &&
                  line.at >= current.excerpt.start &&
                  line.at < current.excerpt.end,
              },
            ]}
          >
            {#if job.vid}<a
                target="_blank"
                rel="noreferrer"
                href={link(job.vid, line.at)}
              >
                {clock(line.at)}
              </a>{:else}<span>{clock(line.at)}</span>{/if}
            <p>
              {#if line.suspect}<span class="tag" data-color="orange">
                  疑似轉錄幻覺
                </span>
              {/if}{line.text}
            </p>
          </div>
        {:else}<div class="empty">這段時間沒有逐字稿</div>{/each}
      {/if}
    </div>
  {:else}
    {@render children()}
    {#if targetAt != null && job.vid}<div class="tools">
        <a
          class="action"
          href={link(job.vid, targetAt)}
          target="_blank"
          rel="noreferrer"
        >
          回看比較時間 {clock(targetAt)} ↗
        </a>
      </div>{/if}
    {#each items as m}
      <div class="event">
        <button class="eventOpen" onclick={() => show(m)}>
          <span class="time">
            {m.title && m.excerpt ? clock(m.excerpt.start) : time(m)}
          </span>
          <span class="description">
            {@render tags(m)}
            <strong>{m.title || m.text}</strong>
            {#if m.summary}<span class="hint">{m.summary}</span>{/if}
            {#if m.excerpt}<span class="hint">
                {pane === "chapter" ? "章節範圍" : "建議回看"}
                {clock(m.excerpt.start)} – {clock(m.excerpt.end)}
              </span>{/if}
          </span>
          <span class="more">看前後文 ›</span>
        </button>
        {#if job.vid}<a
            class="quick"
            target="_blank"
            rel="noreferrer"
            href={link(
              job.vid,
              m.title && m.excerpt ? m.excerpt.start : m.at - 30,
            )}
          >
            {m.title ? "播放片段" : "提前 30 秒"} ↗
          </a>{/if}
      </div>
    {:else}<div class="empty">
        {job.sections?.[pane]?.state === "failed"
          ? "此項分析尚未完成，可續跑失敗區段。"
          : job.state === "done" || job.sections?.[pane]?.state === "done"
            ? pane === "highlight"
              ? "沒有符合收錄門檻的精彩時刻。"
              : "沒有符合的事件，仍可查看逐字稿。"
            : pane === "commands"
              ? "目前已處理的片段尚無符合的事件"
              : job.models?.liveMinutes
                ? "目前尚無符合的事件，直播分析將逐段更新。"
                : "全片分析會在逐字稿完成後逐段更新。"}
      </div>{/each}
  {/if}
</div>

<style>
  .tags {
    display: flex;
    gap: 4px;
    flex-wrap: wrap;
  }
  .chapter-note {
    font-size: 14px;
    color: #535879;
    padding: 12px;
    background: #f6f5ff;
    border-radius: 8px;
    margin: 10px 0;
  }
  .chapter-note summary {
    cursor: pointer;
    font-weight: 600;
  }
  .chapter-note p {
    margin: 10px 0 15px;
  }
  .event,
  .tools,
  .watch,
  .line,
  .eventOpen {
    display: flex;
    gap: 14px;
    align-items: center;
  }
  .event {
    padding: 0 20px;
    border-top: 1px solid var(--border);
  }
  .eventOpen {
    padding: 18px 0;
    background: transparent;
    border: 0;
    text-align: left;
    flex: 1;
    min-width: 0;
    justify-content: flex-start;
  }
  .event:hover {
    background: #faf9ff;
  }
  .eventOpen:hover {
    background: none;
  }
  .description {
    display: grid;
    flex: 1;
    min-width: 0;
    white-space: normal;
    overflow-wrap: anywhere;
    gap: 5px;
  }
  strong {
    font-size: 16px;
  }
  .hint {
    font-size: 13px;
    color: var(--muted);
    font-weight: 400;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  a,
  .more,
  .link {
    color: var(--accent);
    font-size: 13px;
  }
  .quick {
    white-space: nowrap;
    border-left: 1px solid var(--border);
    padding-left: 14px;
  }
  .tools {
    justify-content: space-between;
    padding: 12px 20px;
    border-block: 1px solid var(--border);
    flex-wrap: wrap;
  }
  .details {
    padding: 16px 22px 10px;
    overflow-wrap: anywhere;
  }
  .label {
    color: var(--muted);
    font-size: 13px;
  }
  h3 {
    margin: 5px 0 10px;
  }
  .summary {
    background: #f6f5ff;
    border-radius: 10px;
    padding: 14px;
    line-height: 1.7;
  }
  .summary b {
    display: block;
    color: #5845be;
    font-size: 13px;
    margin-bottom: 3px;
  }
  .watch,
  .range {
    margin-top: 12px;
    font-size: 13px;
  }
  .play {
    background: var(--accent);
    color: white;
    padding: 9px 14px;
    border-radius: 8px;
  }
  .words {
    max-height: 420px;
    overflow: auto;
    position: relative;
    overscroll-behavior: contain;
    border-top: 1px solid var(--border);
  }
  .line {
    padding: 10px 22px;
    align-items: baseline;
    border-bottom: 1px solid #edf0f5;
    overflow-wrap: anywhere;
  }
  .line a,
  .line span {
    font: 600 13px monospace;
    white-space: nowrap;
    color: #6555c8;
  }
  .excerpt {
    background: #f8f8ff;
  }
  .spoken {
    background: #ede9ff;
    box-shadow: inset 4px 0 var(--accent);
    font-weight: 700;
  }
  @media (max-width: 690px) {
    .event,
    .eventOpen {
      align-items: flex-start;
      gap: 8px;
      flex-wrap: wrap;
    }
    .event {
      padding: 14px;
    }
    .eventOpen {
      flex-basis: 100%;
      padding: 0;
    }
    .description {
      flex-basis: 100%;
      order: 2;
    }
    .quick {
      padding-left: 0;
      border: none;
    }
    .more {
      margin-left: auto;
    }
    .details,
    .line,
    .tools {
      padding: 12px;
    }
  }
</style>
