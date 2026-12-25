<script lang="ts">
  import {
    api,
    clock,
    link,
    modelName,
    partialSummary,
    jobPath,
    labels,
    type Asset,
    type Job,
  } from "./api";
  import { getContext } from "svelte";
  import type { Analyze } from "./api";
  const analyze = getContext<Analyze>("analyze");
  let {
    asset,
    siblings,
    jobs,
    removed,
    change,
  }: {
    asset: Asset;
    siblings: Asset[];
    jobs: Job[];
    removed: () => void;
    change: (j: Job, a: string) => Promise<void>;
  } = $props();
  let related = $derived(jobs.filter((j) => j.version === asset.version));
  let err = $state("");
  let lines = $state.raw<{ start: number; text: string; suspect?: boolean }[]>(
      [],
    ),
    query = $state(""),
    page = $state(0);
  let loading = $state(false),
    readError = $state("");
  const size = 50;
  let term = $derived(query.trim().toLowerCase());
  let suspectCount = $derived(lines.filter((l) => l.suspect).length);
  let hideSuspect = $state(false);
  let visible = $derived(hideSuspect ? lines.filter((l) => !l.suspect) : lines);
  let matches = $derived(
    term ? visible.filter((l) => l.text.toLowerCase().includes(term)) : visible,
  );
  let list = $state<HTMLDivElement>();
  function switchText(id: string) {
    const top = list?.getBoundingClientRect().top ?? 0;
    const index = Array.from(list?.querySelectorAll(".line") ?? []).findIndex(
      (el) => el.getBoundingClientRect().bottom > top,
    );
    const sec = matches[page * size + Math.max(index, 0)]?.start ?? 0;
    location.hash = "transcripts/" + id + "/" + sec;
  }
  let assetId = $derived(asset.id);
  $effect(() => {
    const id = assetId;
    let active = true;
    loading = true;
    api<typeof lines>("transcripts/" + id + "/lines")
      .then((v) => {
        if (!active) return;
        lines = v;
        hideSuspect = false;
        const pos = Number(location.hash.split("/")[2]);
        if (pos > 0 && v.length) {
          let i = v.findIndex((l) => l.start >= pos);
          if (i < 0) i = v.length - 1;
          page = Math.floor(i / size);
          requestAnimationFrame(() => {
            const row = list?.querySelectorAll(".line")[i % size];
            if (row && list)
              list.scrollTop +=
                row.getBoundingClientRect().top -
                list.getBoundingClientRect().top;
          });
        }
      })
      .catch((e) => {
        if (active) readError = e.message;
      })
      .finally(() => {
        if (active) loading = false;
      });
    return () => {
      active = false;
    };
  });
  function jump(n: number) {
    page = n;
    if (list) list.scrollTop = 0;
  }
  async function remove() {
    if (!confirm("永久刪除這份逐字稿與時間戳？")) return;
    try {
      await api("versions/" + asset.version + "/delete", {});
      removed();
    } catch (e) {
      err = (e as Error).message;
    }
  }
</script>

<section class="panel reader">
  <div class="heading">
    <div>
      <h2>{asset.title}</h2>
      <small>
        T{asset.version} · {clock(asset.duration)} · {asset.lines.toLocaleString()}
        句 · {asset.source}
      </small>
    </div>
    <a
      class="action"
      href={"/api/transcripts/" + asset.id + "/captions.vtt"}
      download
    >
      下載 VTT
    </a>
  </div>
  <div class="box">
    <div class="call">
      {#if siblings.length > 1}<select
          aria-label="切換逐字稿版本"
          value={asset.version}
          onchange={(e) => switchText(e.currentTarget.value)}
        >
          {#each siblings as s}<option value={s.version}>
              T{s.version} · {s.source}
            </option>{/each}
        </select>{/if}
      <a class="action" href={"#videos/" + asset.video}>回到影片</a><button
        class="primary"
        onclick={() => analyze(asset.version)}
      >
        ＋ 新增分析
      </button>
    </div>
    <small>沿用逐字稿與時間戳，免重新轉錄。歷次判讀結果都會保留。</small>
    {#if err}<p role="alert">{err}</p>{/if}
  </div>
  <div class="block">
    <div class="row">
      <h2>相關任務</h2>
      <small>{related.length} 筆</small>
    </div>
    <div class="history">
      {#each related as j (j.id)}
        <div class="row entry">
          <a href={j.markerCounts && j.count ? "#events/" + j.id : jobPath(j)}>
            <span>
              #{j.id}　{modelName(j)}{#if j.models?.ai && j.models.before}
                · 前 {j.models.before} / 後 {j.models.after} 分鐘{/if}
            </span>
            <span>
              {j.state === "done"
                ? j.models?.only
                  ? "已保存"
                  : j.count + " 個事件 ›"
                : [partialSummary(j), labels[j.state]]
                    .filter(Boolean)
                    .join(" · ") + " ›"}
            </span>
          </a>
          {#if j.models?.only && j.state === "done"}<button
              class="link"
              onclick={() => change(j, "delete")}
            >
              刪除任務
            </button>{/if}
        </div>
      {:else}
        <div class="row">
          <small>尚無關聯任務</small><button
            class="link danger"
            onclick={remove}
          >
            刪除逐字稿
          </button>
        </div>
      {/each}
    </div>
  </div>
  <div class="block text">
    <div class="row">
      <h2>完整逐字稿</h2>
      <input
        type="search"
        class="search"
        aria-label="搜尋逐字稿"
        placeholder="搜尋逐字稿"
        bind:value={query}
        oninput={() => jump(0)}
      />
    </div>
    {#if loading}<p>載入中…</p>{:else if readError}<p role="alert">
        {readError}
      </p>
    {:else}
      {#if suspectCount}
        <div class="notice">
          <label>
            <input
              type="checkbox"
              bind:checked={hideSuspect}
              onchange={() => jump(0)}
            />
            隱藏 {suspectCount} 句疑似轉錄幻覺
          </label>
          <small>
            這些句子的字詞時間戳異常或緊接著重複出現。新分析會略過，原稿與 VTT
            仍保留。
          </small>
        </div>
      {/if}
      <div class="row controls">
        <small>
          {matches.length ? page * size + 1 : 0} – {Math.min(
            matches.length,
            (page + 1) * size,
          )} / {matches.length} 句
        </small>
        <div class="actions">
          <button disabled={!page} onclick={() => jump(page - 1)}>
            上一頁
          </button><button
            disabled={(page + 1) * size >= matches.length}
            onclick={() => jump(page + 1)}
          >
            下一頁
          </button>
        </div>
      </div>
      <div class="lines" bind:this={list}>
        {#each matches.slice(page * size, (page + 1) * size) as line}
          <div class="line">
            {#if asset.vid}<a
                href={link(asset.vid, line.start)}
                target="_blank"
                rel="noreferrer"
              >
                {clock(line.start)}
              </a>{:else}<span>{clock(line.start)}</span>{/if}
            <p>
              {#if line.suspect}<span class="tag" data-color="orange">
                  疑似轉錄幻覺
                </span>
              {/if}{line.text}
            </p>
          </div>
        {:else}<p>找不到相符的逐字稿</p>{/each}
      </div>
    {/if}
  </div>
</section>

<style>
  .notice {
    padding: 10px 12px;
    border-radius: 8px;
    background: #fff5e5;
    color: #80400c;
    font-size: 14px;
  }
  .notice small {
    display: block;
    margin-top: 4px;
    color: inherit;
  }
  .notice input {
    width: auto;
    vertical-align: middle;
  }
  .reader {
    overflow-wrap: anywhere;
  }
  .heading,
  .row {
    flex-wrap: wrap;
  }
  .heading > div {
    flex: 1 1 320px;
    min-width: 0;
  }
  .heading small {
    background: none;
    padding: 0;
  }
  .box,
  .block {
    padding: 18px 22px;
    border-bottom: 1px solid var(--border);
  }
  .box {
    background: #f9f9ff;
  }
  .call,
  .entry a,
  .line {
    display: flex;
    gap: 12px;
  }
  .call select {
    min-width: 0;
    flex: 1;
    max-width: 100%;
    text-overflow: ellipsis;
  }
  .call {
    align-items: center;
    margin-bottom: 10px;
  }
  .entry a {
    flex: 1;
    min-width: 0;
    font-size: 14px;
  }
  .danger,
  [role="alert"] {
    color: #b54332;
  }
  .history {
    max-height: 180px;
    overflow: auto;
    margin-top: 6px;
  }
  .entry a {
    justify-content: space-between;
    padding: 9px 0;
  }
  .entry a span:last-child,
  .entry a:hover {
    color: var(--accent);
  }
  .entry a span:last-child {
    white-space: nowrap;
  }
  .entry + .entry,
  .line {
    border-top: 1px solid var(--border);
  }
  .text .search {
    width: min(230px, 100%);
  }
  .controls {
    margin: 14px 0 8px;
  }
  .lines {
    max-height: 440px;
    overflow: auto;
  }
  .line {
    padding: 10px 0;
    align-items: baseline;
  }
  .line a,
  .line span {
    color: var(--accent);
    font: 600 13px monospace;
  }
  .line a:hover {
    text-decoration: underline;
  }
  @media (max-width: 620px) {
    .call {
      display: grid;
      grid-template-columns: 100%;
    }
    .box,
    .block {
      padding: 14px;
    }
    .entry a {
      flex-wrap: wrap;
      gap: 5px;
    }
    .text .search {
      width: 100%;
    }
  }
</style>
