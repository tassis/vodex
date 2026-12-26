<script lang="ts">
  import DownloadMeter from "./DownloadMeter.svelte";
  import { phaseInfo, type Job } from "./api";
  let { job }: { job: Job } = $props();
  let now = $state(Date.now());
  $effect(() => {
    if (
      job.state !== "running" ||
      !(job.transcribeRetry?.next || job.judgeRetry?.next)
    )
      return;
    now = Date.now();
    const t = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(t);
  });
  let phases = $derived(
    (job.mode === "rejudge"
      ? [true]
      : job.models?.only
        ? [false]
        : [false, true]
    ).map((judge) => {
      const p = phaseInfo(job, judge);
      return {
        judge,
        p,
        retry: p.retry,
        seconds: Math.ceil(((p.retry?.next || 0) - now) / 1000),
      };
    }),
  );
</script>

<div class="phases">
  {#each phases as { judge, p, retry, seconds }}
    <a
      class={{ done: p.done, waiting: p.waiting }}
      href={(judge ? "#events/" : "#transcribe/") + job.id}
    >
      {#if !judge && job.download}
        <DownloadMeter download={job.download} />
      {:else}
        <div>
          <b>{judge ? "判讀" : "轉錄"} · {p.status}</b>
          <span>
            {p.volume}
            {#if !p.live && !p.waiting}　{p.percent}%{/if}
          </span>
        </div>
        {#if !p.live}<progress max="100" value={p.percent}></progress>{/if}
      {/if}
      {#if retry}
        <small class={{ warning: !retry.recovered }}>
          {retry.step} · {retry.recovered ? "重試成功" : "自動重試"}
          {retry.count}/{retry.limit}
          {#if !retry.recovered}
            {#if retry.next && job.state === "running"}
              · {seconds > 0
                ? seconds + " 秒後重試"
                : "重試中"}{:else if !retry.next}
              · 已停止{/if}
            <br />{retry.reason}
          {/if}
        </small>
      {/if}
    </a>
  {/each}
</div>

<style>
  .phases {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(230px, 100%), 1fr));
    gap: 10px;
    padding: 16px 20px;
  }
  a {
    display: grid;
    align-content: start;
    gap: 7px;
    background: #f6f4ff;
    color: var(--accent);
    border: 1px solid transparent;
    padding: 12px 14px;
    border-radius: 10px;
    font-size: 13px;
  }
  a div {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 5px;
  }
  span {
    font-variant-numeric: tabular-nums;
  }
  a:hover {
    border-color: currentColor;
  }
  .done {
    background: #f0faf6;
    color: #137756;
  }
  .waiting {
    background: #f6f7fb;
    color: var(--muted);
  }
  progress {
    width: 100%;
    margin: 0;
    height: 5px;
    accent-color: currentColor;
  }
  small {
    overflow-wrap: anywhere;
    font-size: 12px;
  }
  .warning {
    color: #ac500d;
  }
</style>
