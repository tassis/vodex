<script lang="ts">
  import {
    api,
    clock,
    jobPath,
    sizeText,
    type Job,
    type AudioFile,
  } from "./api";
  let {
    item,
    jobs,
    speech,
    scanning,
    scanError,
    refresh,
    submitted,
    toast,
  }: {
    item: AudioFile;
    jobs: Job[];
    speech: string[];
    scanning: boolean;
    scanError: string;
    refresh: () => Promise<void>;
    submitted: (id: number) => Promise<void>;
    toast: (msg: string) => void;
  } = $props();
  let choice = $state("");
  let model = $derived(speech.includes(choice) ? choice : speech[0] || "");
  let busy = $state(false);
  let history = $derived(
    jobs.filter((j) => j.id === item.id || j.models?.recording === item.id),
  );
  async function act(action: string) {
    if (
      action === "delete" &&
      !confirm(
        "從音訊庫刪除這份音訊？既有逐字稿、判讀結果和已排隊的任務會保留。",
      )
    )
      return;
    if (
      action === "pin" &&
      item.pinned &&
      !confirm("解除固定後將套用保留筆數，較舊的音訊可能會立即移除。確定繼續？")
    )
      return;
    busy = true;
    try {
      const id = await api<number>("audio/" + item.id + "/" + action, {
        asr: model,
        pinned: !item.pinned,
      });
      if (action === "transcribe") await submitted(id);
      else await refresh();
    } catch (e) {
      toast((e as Error).message);
    } finally {
      busy = false;
    }
  }
</script>

<section class="panel">
  <div class="heading">
    <div>
      <h2>{item.title}</h2>
      <small>
        #{item.id} · {clock(item.duration)} · {sizeText(item.bytes)} · {item.pinned
          ? "固定保留"
          : "自動保留"}
      </small>
    </div>
    <div class="actions">
      <button disabled={busy} onclick={() => act("pin")}>
        {item.pinned ? "解除固定" : "固定保留"}
      </button>
      <button data-do="delete" disabled={busy} onclick={() => act("delete")}>
        刪除音訊
      </button>
    </div>
  </div>
  <div class="body">
    <h3>從音訊重新轉錄</h3>
    <p>直接使用本機音訊，不需重新下載。完成後可從逐字稿選擇判讀模型。</p>
    <div class="actions">
      <select
        aria-label="重轉模型"
        disabled={scanning || !speech.length}
        value={model}
        onchange={(e) => (choice = e.currentTarget.value)}
      >
        {#each speech as m}<option value={m}>{m}</option>{:else}<option
            value=""
          >
            {scanning ? "掃描中…" : "找不到語音模型"}
          </option>{/each}
      </select>
      <button
        class="primary"
        disabled={busy || !model}
        onclick={() => act("transcribe")}
      >
        建立轉錄任務
      </button>
    </div>
    {#if scanError}<small>{scanError}</small>{/if}
    <h3>轉錄紀錄</h3>
    {#each history as j}<div class="row">
        <a href={"#transcribe/" + j.id}>#{j.id} · {j.models?.asr || j.stage}</a>
        <a href={j.asset ? "#library/" + j.asset : jobPath(j)}>
          {j.asset ? "開啟逐字稿" : j.stage} →
        </a>
      </div>{:else}<small>相關任務已移除</small>{/each}
  </div>
</section>

<style>
  .body {
    padding: 0 22px 24px;
  }
  p,
  small {
    color: var(--muted);
    font-size: 14px;
  }
  h3 {
    margin: 24px 0 8px;
    font-size: 16px;
  }
  .row {
    border-top: 1px solid var(--border);
    padding: 14px 0;
    font-size: 14px;
    flex-wrap: wrap;
    overflow-wrap: anywhere;
  }
  a {
    color: var(--accent);
  }
  select {
    max-width: 100%;
    flex: 1 1 220px;
  }
  .actions {
    flex-wrap: wrap;
  }
</style>
