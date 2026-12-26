<script lang="ts">
  import { getContext } from "svelte";
  import {
    api,
    clock,
    libraryPath,
    modelName,
    phaseInfo,
    sizeText,
    requestID,
    type Video,
    type AudioFile,
    type Job,
    type Analyze,
  } from "./api";
  let {
    video,
    jobs,
    items,
    speech,
    refresh,
    toast,
    scanning,
    submitted,
  }: {
    video: Video;
    jobs: Job[];
    items: AudioFile[];
    speech: string[];
    refresh: () => Promise<void>;
    toast: (m: string) => void;
    scanning: boolean;
    submitted: (id: number) => Promise<void>;
  } = $props();
  const analyze = getContext<Analyze>("analyze");
  let audio = $derived(items.filter((a) => a.vid === video.vid && !!a.vid));
  let list = $derived(
    video.versions
      .map((v) => ({
        ...v,
        job: jobs.find((j) => j.id === v.producer),
        analyses: jobs.filter((j) => j.version === v.id && !j.models?.only),
      }))
      .reverse(),
  );
  let duration = $derived(
    Math.max(
      0,
      ...video.versions.map((t) => t.duration),
      ...audio.map((a) => a.duration),
    ),
  );
  let show = $state(false),
    chosen = $state(""),
    busy = $state(false);
  let model = $derived(speech.includes(chosen) ? chosen : speech[0]);
  let duplicate = $derived(
    list.find(
      (t) =>
        model &&
        (t.source === model || (!t.asset && t.job?.models?.asr === model)),
    ),
  );
  function status(job: Job, judge: boolean) {
    const p = phaseInfo(job, judge);
    return [
      p.status,
      p.volume,
      job.state === "running" && !p.live && p.percent != null
        ? p.percent + "%"
        : "",
    ]
      .filter(Boolean)
      .join(" · ");
  }
  async function act(a: AudioFile, action: string) {
    if (
      action === "delete" &&
      !confirm("釋放此快取？已儲存的逐字稿、分析和已排隊重轉的工作都會保留。")
    )
      return;
    if (
      action === "pin" &&
      a.pinned &&
      !confirm("解除固定後會套用筆數限制，較舊的音訊可能立即釋放。")
    )
      return;
    busy = true;
    try {
      await api("audio/" + a.id + "/" + action, { pinned: !a.pinned });
      await refresh();
    } catch (e) {
      toast((e as Error).message);
    } finally {
      busy = false;
    }
  }
  async function run() {
    busy = true;
    try {
      const request = requestID();
      const id = audio.length
        ? await api<number>("audio/" + audio[0].id + "/transcribe", {
            asr: model,
            request,
          })
        : await api<number>("jobs", {
            mode: "audio",
            url: "https://youtu.be/" + video.vid,
            name: video.title,
            models: { request, workflow: true, asr: model, only: true },
          });
      show = false;
      await submitted(id);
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
      <h2>{video.title}</h2>
      <small>
        {duration ? clock(duration) + " · " : ""}{video.kind === "live"
          ? "直播追錄"
          : video.vid || "本機字幕"}
      </small>
    </div>
    {#if video.vid}<button class="primary" onclick={() => (show = !show)}>
        {show ? "取消" : "＋ 新增轉錄"}
      </button>{/if}
  </div>
  {#if video.vid}
    <div class="cache">
      {#each audio as a}
        <div class="row">
          <span>
            {a.pinned ? "固定保留" : "音訊快取"} · {sizeText(a.bytes)}
          </span>
          <div class="actions">
            <button class="link" disabled={busy} onclick={() => act(a, "pin")}>
              {a.pinned ? "解除固定" : "固定保留"}
            </button>
            <button
              class="link"
              disabled={busy}
              onclick={() => act(a, "delete")}
            >
              釋放音訊
            </button>
          </div>
        </div>
      {:else}沒有已保存的音訊 · 新增語音轉錄時需下載原片音訊{/each}
    </div>
    {#if show}<div class="new">
        <label>
          語音轉錄模型<select
            value={model}
            onchange={(e) => (chosen = e.currentTarget.value)}
          >
            {#each speech as m}<option value={m}>{m}</option>{:else}<option>
                {scanning ? "掃描中…" : "找不到可用的語音模型"}
              </option>{/each}
          </select>
        </label>
        {#if duplicate}<small>
            已有相同模型的 T{duplicate.id}，再次執行會保留兩份版本。
          </small>{/if}
        <button disabled={!model || busy || scanning} onclick={run}>
          {audio.length ? "使用快取重轉" : "下載並轉錄"}
        </button>
      </div>{/if}
  {/if}
  {#each list as t (t.id)}
    <article>
      <div class="row">
        <div>
          <b>
            <em>T{t.id}</em>{t.source || t.job?.models?.asr || "取得文字稿"}
          </b>
          <small>
            {t.asset
              ? "轉錄完成 · " + t.lines.toLocaleString() + " 句"
              : t.job
                ? status(t.job, false)
                : "未完成"}
          </small>
        </div>
        <div class="actions">
          {#if t.asset}<a class="action" href={libraryPath(t.id)}>
              逐字稿
            </a>{:else if t.job}<a
              class="action"
              href={"#transcribe/" + t.job.id}
            >
              轉錄進度
            </a>{/if}
          <button onclick={() => analyze(t.id)}>＋ 新增分析</button>
        </div>
      </div>
      {#if t.job?.cacheWarning}<small class="fail">
          {t.job.cacheWarning}
        </small>{/if}
      {#if t.job && !t.asset && t.job.mode !== "live"}<progress
          aria-label={t.job.download ? "音訊下載" : "轉錄進度"}
          max="100"
          value={phaseInfo(t.job, false).percent}
        ></progress>{/if}
      {#each t.analyses as j (j.id)}
        <a class="branch" href={"#events/" + j.id}>
          <span>A{j.id}　{modelName(j)}</span><span
            class={{ fail: j.state === "failed" }}
          >
            {status(j, true)}　›
          </span>
          {#if j.state === "running"}<progress
              aria-label="分析進度"
              max="100"
              value={phaseInfo(j, true).percent}
            ></progress>{/if}
        </a>
      {:else}<small class="none">尚未安排分析</small>{/each}
    </article>
  {:else}<div class="empty">此影片目前只保留音訊，可新增轉錄。</div>{/each}
</section>

<style>
  .heading,
  .row,
  .actions,
  .branch {
    flex-wrap: wrap;
  }
  section {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .heading div,
  .row div {
    min-width: 0;
  }
  h2 {
    margin-bottom: 6px;
  }
  .cache,
  .new {
    padding: 12px 22px;
    background: #f6f5ff;
    font-size: 13px;
    color: #584d8c;
  }
  .new {
    display: grid;
    gap: 10px;
    padding-bottom: 18px;
  }
  select {
    display: block;
    width: 100%;
    margin-top: 5px;
  }
  article {
    padding: 22px;
    border-top: 1px solid var(--border);
  }
  em {
    font-size: 12px;
    color: var(--accent);
    font-weight: 650;
    font-style: normal;
    padding: 3px 8px;
    border-radius: 6px;
    background: #efebff;
    margin-right: 9px;
  }
  small {
    display: block;
    margin-top: 6px;
  }
  .branch {
    border-left: 2px solid #ded9fb;
    display: flex;
    margin: 12px 0 0 12px;
    gap: 6px;
    padding: 10px 14px;
    justify-content: space-between;
    background: #f8f9fd;
    color: var(--muted);
    font-size: 13px;
  }
  .branch span:first-child {
    font-weight: 600;
    color: #323d56;
  }
  .branch:hover {
    background: #f1efff;
  }
  .none {
    margin-top: 16px;
  }
  .fail {
    color: #b6441f;
  }
  progress {
    display: block;
    width: 100%;
    height: 6px;
    margin-top: 8px;
  }
</style>
