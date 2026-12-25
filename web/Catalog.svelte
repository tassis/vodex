<script lang="ts">
  import type { Snippet } from "svelte";
  let {
    title,
    section,
    entries,
    active,
    empty,
    actions,
    children,
  }: {
    title: string;
    section: "transcripts" | "events" | "transcribe" | "videos";
    entries: {
      id: number;
      title: string;
      detail: string;
      meta: string;
      percent?: number;
    }[];
    active?: number;
    empty: string;
    actions?: Snippet;
    children: Snippet;
  } = $props();
  let search = $state("");
  let matches = $derived(
    entries.filter((e) =>
      (e.title + " " + e.meta + " " + e.detail)
        .toLowerCase()
        .includes(search.trim().toLowerCase()),
    ),
  );
</script>

<div class="intro">
  <h1>{title}</h1>
  <div class="actions">
    {@render actions?.()}
    <a
      class="action"
      href={section !== "events" ? "#dashboard" : "#transcripts"}
    >
      {section !== "events" ? "＋ 新增任務" : "從逐字稿判讀"}
    </a>
  </div>
</div>
{#if entries.length}
  <div class="layout">
    <aside class="panel">
      <div class="heading">
        <h2>
          {{
            transcripts: "逐字稿版本",
            videos: "所有影片",
            transcribe: "轉錄任務",
            events: "分析版本",
          }[section]}
        </h2>
        <small>{matches.length} 筆</small>
      </div>
      <div class="lookup">
        <input
          class="search"
          type="search"
          aria-label="搜尋標題、模型或來源"
          placeholder="搜尋標題、模型或來源"
          bind:value={search}
        />
      </div>
      <div class="list">
        {#each matches as e (e.id)}
          <a
            class={["job", { active: active === e.id }]}
            aria-current={active === e.id ? "true" : undefined}
            href={"#" + section + "/" + e.id}
          >
            <b>{e.title}</b><span>{e.detail}</span><small>
              {e.meta}
            </small>{#if e.percent != null}<progress
                aria-label="階段進度"
                max="100"
                value={e.percent}
              ></progress>{/if}
          </a>
        {:else}<p>找不到相符的影片</p>{/each}
      </div>
    </aside>
    {@render children()}
  </div>
{:else}<div class="panel empty">
    <h3>{empty}</h3>
    <a class="action" href={section === "events" ? "#library" : "#dashboard"}>
      {section === "events" ? "前往逐字稿庫" : "前往總覽"}
    </a>
  </div>{/if}

<style>
  .intro {
    flex-wrap: wrap;
  }
  .lookup {
    padding: 12px 14px 4px;
  }
  span {
    color: var(--accent);
    font-size: 13px;
    font-weight: 600;
  }
  p {
    text-align: center;
    color: var(--muted);
    padding: 24px 0;
  }
</style>
