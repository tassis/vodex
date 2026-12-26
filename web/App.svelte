<script lang="ts">
  import { onMount } from "svelte";
  import Models from "./Models.svelte";
  import ToolCheck from "./ToolCheck.svelte";
  import VideoDetail from "./VideoDetail.svelte";
  import ProfilePicker from "./ProfilePicker.svelte";
  import Profiles from "./Profiles.svelte";
  let manager = $state<Profiles>();
  import Analyze from "./Analyze.svelte";
  import { loadProfiles, presets } from "./profiles.svelte";
  import { setContext } from "svelte";
  import {
    requestID,
    type Profile,
    type Video,
    type Analyze as AnalyzeAction,
  } from "./api";
  let analyzer: Analyze;
  setContext<AnalyzeAction>("analyze", (id, from) => analyzer.show(id, from));
  let draft = $state<Profile>();
  let videos = $state<Video[]>([]);
  import Library from "./Library.svelte";
  import Workspace from "./Workspace.svelte";

  import Catalog from "./Catalog.svelte";
  import Dashboard from "./Dashboard.svelte";
  import {
    api,
    clock,
    jobPath,
    phaseInfo,
    sizeText,
    type AudioFile,
    resultJob,
    modelName,
    type Job,
    type Asset,
    type Config,
  } from "./api";
  let advanced = $state(false);
  let cfg = $state<Config>();
  let speech = $state<string[]>([]),
    language = $state<string[]>([]);
  let asr = $state(""),
    llm = $state(""),
    scanning = $state(false),
    scanError = $state("");
  let scanVersion = 0;
  async function discover(c?: Config) {
    const ticket = ++scanVersion;
    scanning = true;
    scanError = "";
    const initial = !!c;
    try {
      if (!c) {
        c = await api<Config>("config");
        if (ticket !== scanVersion) return;
        cfg = c;
      }
      if (!c.configured) {
        speech = [];
        language = [];
        asr = "";
        llm = "";
        scanError = "伺服器尚未設定 oMLX，可使用文字稿與關鍵字比對。";
        return;
      }
      const list = await api<{ id: string; model_type?: string }[]>("models");
      if (ticket !== scanVersion) return;
      const audio = (m: (typeof list)[number]) =>
        m.model_type
          ? ["audio_stt", "stt", "asr"].includes(m.model_type)
          : /whisper|asr|parakeet|transcrib|sensevoice/i.test(m.id);
      const hadLanguage = language.length > 0;
      speech = list.filter(audio).map((m) => m.id);
      language = list
        .filter((m) =>
          m.model_type
            ? ["llm", "vlm", "text", "chat"].includes(m.model_type)
            : !audio(m) && !/tts|embed|rerank|aligner/i.test(m.id),
        )
        .map((m) => m.id);
      if (!speech.includes(asr))
        asr = speech.includes(c.asr) ? c.asr : (speech[0] ?? "");
      if (
        initial ||
        (llm !== ":transcript-only:" &&
          !language.includes(llm) &&
          llm !== "") ||
        (!hadLanguage && !llm)
      )
        llm = language.includes(c.llm)
          ? c.llm
          : language.includes("qwen4")
            ? "qwen4"
            : "";
      if (!list.length) scanError = "oMLX 沒有列出模型";
    } catch (e) {
      if (ticket === scanVersion) scanError = (e as Error).message;
    } finally {
      if (ticket === scanVersion) scanning = false;
    }
  }

  let keepAudio = $state(false);
  let audio = $state<{ items: AudioFile[]; free: number }>({
    items: [],
    free: 0,
  });
  let jobs = $state<Job[]>([]),
    loaded = $state(false);
  const tabs = [
    {
      id: "dashboard",
      name: "總覽",
      icon: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
    },
    {
      id: "videos",
      name: "影片庫",
      icon: "M4 4h4v16H4z M11 4v16 M15 5l4-1 3 15-4 1z",
    },
    {
      id: "transcripts",
      name: "逐字稿庫",
      icon: "M5 3h14v18H5z M9 8h6M9 12h6M9 16h4",
    },
    {
      id: "events",
      name: "事件分析",
      icon: "M6 3h12a1 1 0 0 1 1 1v17l-7-5-7 5V4a1 1 0 0 1 1-1z M9 8h6",
    },
  ] as const;
  let hash = $state(location.hash);
  let route = $derived(hash.slice(1).split("/"));
  let page = $derived(
    route[0] === "transcribe"
      ? "transcribe"
      : route[0] === "library"
        ? "transcripts"
        : route[0] === "audio"
          ? "videos"
          : (tabs.find((t) => t.id === route[0])?.id ?? "dashboard"),
  );
  let id = $derived(Number(route[1]));
  let results = $derived(jobs.filter(resultJob));
  const group = (j: Job) => j.version || -j.id;
  let groups = $derived.by(() => {
    const groups = new Map<number, Job[]>();
    for (const j of results) {
      const key = group(j);
      if (!groups.has(key)) groups.set(key, []);
      if (j.final) groups.get(key)!.unshift(j);
      else groups.get(key)!.push(j);
    }
    return [...groups.values()];
  });
  let video = $derived(
    videos.find((v) =>
      route[0] === "audio"
        ? v.vid === audio.items.find((a) => a.id === id)?.vid
        : v.id === id,
    ) ?? videos[0],
  );
  let videoEntries = $derived(
    videos.map((v) => {
      const a = jobs.filter((j) => j.video === v.id && !j.models?.only);
      const cache = audio.items.find((x) => !!v.vid && x.vid === v.vid);
      const length = Math.max(
        0,
        cache?.duration ?? 0,
        ...v.versions.map((t) => t.duration),
      );
      const pending = a.filter((j) => j.state === "waiting").length;
      return {
        id: v.id,
        title: v.title,
        detail:
          "逐字稿 " +
          v.versions.filter((t) => t.asset).length +
          "/" +
          v.versions.length +
          " · 分析 " +
          a.filter((j) => j.state === "done").length +
          "/" +
          a.length +
          (pending ? " · " + pending + " 等待" : ""),
        meta: [
          length ? clock(length) : "",
          cache
            ? "快取 " + sizeText(cache.bytes)
            : v.kind === "live"
              ? "直播追錄"
              : v.vid || "本機字幕",
        ]
          .filter(Boolean)
          .join(" · "),
      };
    }),
  );
  let assets = $derived<Asset[]>(
    videos
      .flatMap((v) =>
        v.versions
          .filter((t) => t.asset)
          .map((t) => ({
            id: t.asset,
            video: v.id,
            version: t.id,
            source: t.source,
            title: v.title,
            vid: v.vid,
            duration: t.duration,
            lines: t.lines,
          })),
      )
      .sort((a, b) => b.version - a.version),
  );
  const rank = (j: Job) =>
    j.state === "running"
      ? 0
      : j.state === "queued"
        ? 1
        : j.state === "done"
          ? 3
          : 2;
  const sortQueue = (a: Job, b: Job) =>
    rank(a) - rank(b) || (a.state === "queued" ? a.id - b.id : b.id - a.id);
  function stageEntry(j: Job, judge: boolean) {
    const info = phaseInfo(j, judge);
    const model = judge
      ? modelName(j)
      : j.mode === "live"
        ? modelName(j)
        : j.stats?.source && j.stats.source !== "oMLX 語音"
          ? j.stats.source
          : j.models?.asr || "字幕";
    return {
      id: j.id,
      title: j.title,
      detail:
        info.status +
        (info.volume ? " · " + info.volume : "") +
        (info.retry?.next && j.state === "running"
          ? " · 重試 " + info.retry.count + "/" + info.retry.limit
          : ""),
      meta: "#" + j.id + " · " + model,
      percent:
        info.done || info.waiting || info.live ? undefined : info.percent,
    };
  }
  let transcription = $derived(
    jobs
      .filter((j) => j.mode !== "rejudge")
      .sort((a, b) => Number(!!a.asset) - Number(!!b.asset) || sortQueue(a, b)),
  );
  let reading = $derived(
    transcription.find((j) => j.id === id) ?? transcription[0],
  );
  let assessments = $derived(
    jobs.filter((j) => !j.models?.only).sort(sortQueue),
  );
  let current = $derived(
    assessments.find((j) => j.id === id) ??
      (assessments[0]?.state === "done" ? groups[0]?.[0] : assessments[0]),
  );
  // The first row changes when a live analysis moves between running and
  // waiting. Resolve the implicit selection once, before the next poll.
  let lastEvents = $state<{ id: number; path: string }>();
  $effect(() => {
    if (page !== "events" || !loaded || !current) return;
    if (!id) {
      replaceRoute("#events/" + current.id);
      return;
    }
    if (id === current.id) lastEvents = { id, path: hash };
  });
  let eventsLink = $derived(
    lastEvents && assessments.some((j) => j.id === lastEvents?.id)
      ? lastEvents.path
      : "#events",
  );
  let versions = $derived(
    current?.state === "done"
      ? groups.find((g) => group(g[0]) === group(current!))
      : undefined,
  );
  let selected = $derived(
    assets.find((a) =>
      route[0] === "library" ? a.id === id : a.version === id,
    ) ?? assets[0],
  );
  let eventEntries = $derived([
    ...assessments
      .filter((j) => j.state !== "done")
      .map((j) => stageEntry(j, true)),
    ...groups.map((g) => {
      const item = g.find((j) => j.id === id) ?? g[0];
      return {
        id: item.id,
        title: item.title,
        detail: item.count + " 個事件 · " + g.length + " 個判讀版本",
        meta:
          "T" +
          (item.version || "?") +
          " · A" +
          item.id +
          " · " +
          modelName(item),
      };
    }),
  ]);
  let assetEntries = $derived(
    assets.map((a) => ({
      id: a.version,
      title: a.title,
      detail: clock(a.duration) + " · " + a.lines.toLocaleString() + " 句",
      meta: "T" + a.version + " · " + a.source,
    })),
  );
  let url = $state(""),
    mode = $state("auto"),
    files = $state<FileList>(),
    busy = $state(false),
    msg = $state("");
  let input = $state<HTMLInputElement>();
  let live = $state(false);
  let liveMinutes = $state(10);
  let liveModel = $state<string>();
  let liveLLM = $derived(
    liveModel === ""
      ? ""
      : liveModel && language.includes(liveModel)
        ? liveModel
        : language.includes(llm)
          ? llm
          : (language[0] ?? ""),
  );
  let only = $derived(live ? !liveLLM : llm === ":transcript-only:");
  let activeProfile = $derived(draft ?? presets.items[0]);
  let liveAfter = $derived(
    Math.max(
      2,
      ...(activeProfile?.rules
        ?.filter((r) => r.enabled)
        .map((r) => r.after) ?? [
        activeProfile?.commands ? activeProfile.after : 2,
      ]),
    ),
  );

  let version = 0,
    timeout: number;
  function toast(text: string) {
    msg = text;
    clearTimeout(timeout);
    timeout = window.setTimeout(() => (msg = ""), 4400);
  }
  function error(e: unknown) {
    toast((e as Error).message);
  }

  async function refresh() {
    const token = ++version;
    try {
      if (!cfg) {
        cfg = await api<Config>("config");
        void discover(cfg);
      }
      const [list, library, recorded] = await Promise.all([
        api<Job[]>("jobs"),
        api<Video[]>("videos"),
        api<typeof audio>("audio"),
        presets.items.length ? null : loadProfiles(),
      ]);
      if (token !== version) return;
      jobs = list;
      videos = library;
      audio = recorded;
      loaded = true;
      if (route[0] === "audio" && video) replaceRoute("#videos/" + video.id);
      if (page === "dashboard" && id) {
        const j = list.find((j) => j.id === id);
        if (j?.state === "done") {
          const next = j.models?.only
            ? list.find(
                (x) =>
                  x.version === j.version &&
                  x.mode === "rejudge" &&
                  x.id > j.id,
              )
            : undefined;
          replaceRoute(jobPath(next ?? j));
        }
      }
    } catch (e) {
      if (token === version) error(e);
    }
  }
  function replaceRoute(next: string) {
    history.replaceState(null, "", next);
    hash = location.hash;
  }
  function navigate(next: string) {
    location.hash = next;
    hash = location.hash;
  }
  async function submitted(task: number) {
    navigate("#dashboard/" + task);
    await refresh();
  }
  onMount(() => {
    let stop = false,
      t: number;
    async function poll() {
      await refresh();
      if (!stop) t = window.setTimeout(poll, 2000);
    }
    poll();
    return () => {
      stop = true;
      clearTimeout(t);
      clearTimeout(timeout);
    };
  });
  function normalizedID(raw: string) {
    try {
      const u = new URL(raw);
      if (u.hostname === "youtu.be") return u.pathname.slice(1);
      if (/^(www\.|m\.|music\.)?youtube\.com$/.test(u.hostname))
        return u.searchParams.get("v") ?? u.pathname.split("/")[2];
    } catch {
      return "";
    }
    return "";
  }
  async function add(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      const file = live ? undefined : files?.[0];
      const judge = live ? liveLLM : llm;
      if (file && (!file.size || file.size > 8e6))
        throw Error("請選取 8 MB 以內的非空白字幕");
      if (!live && !file) {
        const vid = normalizedID(url.trim());
        const existing = videos.find((v) => v.vid && v.vid === vid);
        if (existing) {
          navigate("#videos/" + existing.id);
          toast("影片已在庫中，可從這裡新增轉錄或分析");
          return;
        }
      }
      const id = await api<number>("jobs", {
        url: url.trim(),
        mode: live ? "live" : file ? "subs" : mode,
        models: {
          asr: !live && (file || mode === "subs") ? "" : asr,
          llm: only ? "" : judge,
          liveMinutes: live && !only ? liveMinutes : undefined,
          ai: !!judge && !only,
          request: requestID(),
          workflow: true,
          profile: judge && !only ? activeProfile : undefined,
          only,
          keepAudio: keepAudio && !live && !file && mode !== "subs",
        },
        subtitle: file ? await file.text() : "",
        name: file?.name || "",
      });
      url = "";
      draft = undefined;
      advanced = false;
      keepAudio = false;
      files = new DataTransfer().files;
      await submitted(id);
    } catch (e) {
      error(e);
    } finally {
      busy = false;
    }
  }

  async function logout() {
    try {
      await api("logout", {});
      location.replace("/login");
    } catch (e) {
      error(e);
    }
  }

  async function change(job: Job, action: string) {
    if (
      action === "delete" &&
      !confirm(
        job.asset
          ? job.models?.only
            ? "移除這筆轉錄任務？逐字稿和相關分析會保留。"
            : "刪除此任務和判讀結果？完整逐字稿會保留在逐字稿庫。"
          : "刪除此任務和未完成的進度？",
      )
    )
      return;
    try {
      if (action === "final") {
        const previous = jobs.find((j) => j.final && j.version === job.version);
        if (
          previous &&
          !confirm(
            "改用 A" +
              job.id +
              " 作為定稿？先前的 A" +
              previous.id +
              " 仍會保留。",
          )
        )
          return;
      }
      await api("jobs/" + job.id + "/" + action, {});
      if (action === "final")
        toast("A" + job.id + " 已設為定稿，之後優先開啟此版本");
      if (action === "unfinal") toast("已取消定稿，所有版本仍會保留");
      if (
        action === "delete" &&
        page !== "transcripts" &&
        page !== "videos" &&
        id === job.id
      )
        replaceRoute("#" + page);
      await refresh();
    } catch (e) {
      error(e);
    }
  }
</script>

<svelte:window
  onhashchange={() => {
    hash = location.hash;
    window.scrollTo(0, 0);
  }}
/>
<header>
  <div class="wrap bar">
    <div class="brand">
      <svg width="34" height="34" viewBox="0 0 36 36">
        <rect width="36" height="36" rx="11" fill="#6345ec" /><path
          d="M9 16v5m5-10v15m5-18v20m5-15v10m5-7v4"
          stroke="white"
          stroke-width="2.6"
          stroke-linecap="round"
        />
      </svg>vodex
    </div>

    <nav aria-label="主要導覽">
      {#each tabs as tab}
        <a
          id={tab.id}
          href={tab.id === "events" ? eventsLink : "#" + tab.id}
          aria-current={(page === "transcribe" ? "dashboard" : page) === tab.id
            ? "page"
            : undefined}
        >
          <svg
            width="18"
            height="18"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <path d={tab.icon} />
          </svg>{tab.name}
        </a>
      {/each}
    </nav>
    <div class="utilities">
      <Models
        {speech}
        {language}
        {scanning}
        error={scanError}
        rescan={() => discover()}
      />
      <ToolCheck />
      <button class="link logout" onclick={logout}>登出</button>
    </div>
  </div>
</header>
<main class="wrap">
  <div hidden={page !== "dashboard"}>
    <div class="intro">
      <h1>工作總覽</h1>
      <div class="totals">
        <a href="#videos"><b>{videos.length}</b> 影片</a>
        <span>
          <b>{jobs.filter((j) => j.state === "running").length}</b> 執行中
        </span>
        <span>
          <b>
            {jobs.filter((j) => j.state === "waiting" || j.state === "queued")
              .length}
          </b> 等待
        </span>
        <span>
          <b>{jobs.filter((j) => j.state === "failed").length}</b> 失敗
        </span>
        <span>
          <b>{jobs.filter((j) => j.state === "cancelled").length}</b> 暫停
        </span>
      </div>
    </div>
    <Dashboard
      {jobs}
      {loaded}
      id={page === "dashboard" ? id : 0}
      filter={page === "dashboard" ? route[1] : ""}
      {change}
      {toast}
    >
      {#if loaded && audio.free < 1073741824 && !live && mode !== "subs" && !files?.length}
        <a class="disk" href="#videos">
          磁碟可用 {sizeText(audio.free)}，長片下載可能空間不足。管理音訊 →
        </a>
      {/if}
      <form id="new" class="panel" onsubmit={add}>
        <div class="tabs intake">
          <button
            type="button"
            aria-pressed={!live}
            class={{ active: !live }}
            onclick={() => (live = false)}
          >
            影片存檔
          </button>
          <button
            id="live-mode"
            type="button"
            aria-pressed={live}
            class={{ active: live }}
            disabled={!!files?.length}
            onclick={() => (live = true)}
          >
            直播追錄
          </button>
        </div>
        <div class="inputs">
          <label class="url">
            <svg
              width="18"
              height="18"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
            >
              <path
                d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-2 2M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l2-2"
              />
            </svg>
            <input
              id="url"
              bind:value={url}
              placeholder={live
                ? "貼上正在直播的 YouTube 連結"
                : "貼上 YouTube 直播存檔連結"}
              aria-label="YouTube 影片連結"
            />
          </label>
          <button
            class="primary"
            id="submit"
            disabled={!loaded ||
              busy ||
              scanning ||
              (live
                ? !asr || (!only && !activeProfile)
                : !files?.length && mode === "audio" && !asr)}
          >
            {live ? "開始追錄" : "＋ 加入佇列"}
          </button>
        </div>
        {#if live}
          <div class="choices">
            <label>
              語音模型
              <select
                id="live-asr"
                bind:value={asr}
                disabled={scanning || !speech.length}
              >
                {#if !speech.length}<option value="">
                    {scanning ? "掃描中…" : "找不到語音模型"}
                  </option>{/if}
                {#each speech as name}<option value={name}>
                    {name}
                  </option>{/each}
              </select>
            </label>
            <label>
              判讀模型
              <select
                id="live-llm"
                value={liveLLM}
                onchange={(e) => (liveModel = e.currentTarget.value)}
                disabled={scanning}
              >
                {#each language as name}<option value={name}>
                    {name}
                  </option>{/each}
                <option value="">只保存逐字稿，稍後判讀</option>
              </select>
            </label>
            {#if !only}
              <label>
                分析區段
                <select id="live-minutes" bind:value={liveMinutes}>
                  {#each [10, 15, 20] as n}<option value={n}>
                      {n} 分鐘
                    </option>{/each}
                </select>
              </label>
            {/if}
          </div>
          {#if !only}<ProfilePicker bind:draft />{/if}
          <div class="setup">
            <small>
              約每 30 秒保存逐字稿。{#if !only}等 {liveAfter} 分鐘後文，首次在轉錄滿
                {liveMinutes + liveAfter} 分鐘後判讀，結束時補完尾段。{/if}
            </small>
          </div>
          <small>斷線會立即重試，最多等 10 分鐘。期間可貼復播網址接續。</small>
        {:else}<div class="setup">
            <span>
              {files?.length || mode === "subs"
                ? "文字稿"
                : mode === "audio"
                  ? "語音轉錄"
                  : "自動取得逐字稿"} → {only
                ? "保存逐字稿"
                : llm || "關鍵字比對"}{!only && llm
                ? " · " + (draft ?? presets.items[0])?.name
                : ""}
            </span><button
              type="button"
              aria-expanded={advanced}
              class="link"
              onclick={() => (advanced = !advanced)}
            >
              {advanced ? "收合設定 ▴" : "調整模型與範圍 ▾"}
            </button>
          </div>
          <div hidden={!advanced}>
            <div class="choices">
              <label>
                處理方式
                {#if files?.length}
                  <select disabled><option>文字稿</option></select>
                {:else}
                  <select id="mode" bind:value={mode}>
                    <option value="auto">自動</option><option value="audio">
                      語音轉錄
                    </option><option value="subs">文字稿</option>
                  </select>
                {/if}
              </label>
              <label>
                語音轉錄模型
                {#if mode === "subs" || files?.length}
                  <select id="asr" disabled>
                    <option>使用文字稿，免轉錄</option>
                  </select>
                {:else}
                  <select
                    id="asr"
                    bind:value={asr}
                    disabled={scanning || !speech.length}
                  >
                    {#if !speech.length}<option value="">
                        {scanning ? "掃描中…" : "找不到語音模型"}
                      </option>{/if}
                    {#each speech as id}<option value={id}>{id}</option>{/each}
                  </select>
                {/if}
              </label>
              <label>
                判讀模型
                <select id="llm" bind:value={llm} disabled={scanning}>
                  {#each language as id}<option value={id}>{id}</option>{/each}
                  <option value="">僅關鍵字比對</option>
                  <option value=":transcript-only:">
                    只保存逐字稿，稍後判讀
                  </option>
                </select>
              </label>
            </div>
            {#if cfg?.audioEvents && !files?.length}
              <small>
                {mode === "audio"
                  ? "會同步偵測笑聲、尖叫等聲音線索。"
                  : "使用現成字幕時沒有聲音線索。想找笑聲或尖叫，請選語音轉錄。"}
              </small>
            {/if}
            {#if mode !== "subs" && !files?.length}
              <label class="toggle retain">
                <input
                  type="checkbox"
                  bind:checked={keepAudio}
                />固定保留本次下載的音訊<span>
                  一般音訊保留最近 {cfg?.retainAudio ?? 1} 筆
                </span>
              </label>
            {/if}
            {#if llm && !only}<ProfilePicker bind:draft />{/if}
          </div>
          {#if scanError}<small class="warning">{scanError}</small>{/if}
          <div class="sub">
            <span>
              {only
                ? "完成後會保存在逐字稿庫，可隨時選擇模型判讀。"
                : files?.length
                  ? "影片連結選填，填寫後可點擊時間回看。"
                  : mode === "auto"
                    ? asr
                      ? "優先使用中文字幕，沒有字幕時改用所選的語音模型。"
                      : "沒有可用的語音模型，目前只能分析中文字幕。"
                    : mode === "subs"
                      ? "只分析影片提供的中文字幕。"
                      : "每 5 分鐘儲存轉錄進度，中斷後可續跑。"}
            </span>
            <input
              id="file"
              type="file"
              bind:this={input}
              bind:files
              accept=".srt,.vtt"
              hidden
            />
            <button
              type="button"
              class="link"
              onclick={() =>
                files?.length
                  ? (files = new DataTransfer().files)
                  : input?.click()}
            >
              <span id="filename">
                {files?.length ? files[0].name + " ×" : "↑ 匯入字幕"}
              </span>
            </button>
          </div>
        {/if}
        {#if live && scanError}<small class="warning">{scanError}</small>{/if}
      </form>
    </Dashboard>
  </div>
  {#if loaded && page === "videos"}
    <div class="storage">
      <small class={{ low: audio.free < 1073741824 }}>
        可用空間 {sizeText(audio.free)} · 已快取 {audio.items.length} 筆音訊
      </small>
      <small>一般音訊保留最近 {cfg?.retainAudio ?? 1} 筆 · 固定項目另計</small>
    </div>
  {/if}
  {#if !loaded}<div class="empty">載入工作台…</div>
  {:else if page === "transcribe"}
    <Catalog
      title="轉錄進度"
      section="transcribe"
      entries={transcription.map((j) => stageEntry(j, false))}
      active={reading?.id}
      empty="貼上影片連結或匯入字幕後，可在這裡查看逐字稿。"
    >
      {#if reading}{#key reading.id}<Workspace
            {jobs}
            current={reading}
            transcript
            {change}
            {toast}
          />{/key}{/if}
    </Catalog>
  {:else if page === "videos"}
    <Catalog
      title="影片庫"
      section="videos"
      entries={videoEntries}
      active={video?.id}
      empty="從總覽新增影片，即可在這裡查看各版本進度。"
    >
      {#if video}{#key video.id}<VideoDetail
            {video}
            {jobs}
            items={audio.items}
            {speech}
            {scanning}
            {refresh}
            {submitted}
            {toast}
          />{/key}{/if}
    </Catalog>
  {:else if page === "transcripts"}
    <Catalog
      title="逐字稿庫"
      section="transcripts"
      entries={assetEntries}
      active={selected?.version}
      empty="完成轉錄或匯入字幕後，逐字稿會保存在這裡。"
    >
      {#if selected}
        {#key selected.version}
          <Library
            asset={selected}
            siblings={assets.filter((t) => t.video === selected?.video)}
            {jobs}
            {change}
            removed={() => {
              replaceRoute("#transcripts");
              void refresh();
            }}
          />
        {/key}
      {/if}
    </Catalog>
  {:else if page === "events"}
    <Profiles bind:this={manager} />
    <Catalog
      title="事件分析"
      section="events"
      entries={eventEntries}
      active={current?.id}
      empty="尚無判讀任務。可以從逐字稿庫選擇影片，建立判讀任務。"
    >
      {#snippet actions()}
        <button
          class="action"
          aria-haspopup="dialog"
          onclick={() => manager?.show().catch(error)}
        >
          管理分析設定檔
        </button>
      {/snippet}
      {#if current}
        {#key current.id}
          <Workspace
            {jobs}
            {current}
            {versions}
            onPane={(pane) =>
              replaceRoute("#events/" + current!.id + "/" + pane)}
            {change}
            {toast}
            {language}
            openAnalysis={async (id) => {
              await refresh();
              navigate("#events/" + id);
            }}
          />
        {/key}
      {/if}
    </Catalog>
  {/if}
</main>
<Analyze
  bind:this={analyzer}
  {videos}
  {language}
  {scanning}
  {jobs}
  defaultModel={llm}
  submitted={async (id) => {
    navigate("#events/" + id);
    await refresh();
  }}
/>
{#if msg}<div role="status" id="toast">{msg}</div>{/if}

<style>
  .disk {
    display: block;
    margin-bottom: 12px;
    color: #92400e;
    font-size: 13px;
    padding: 10px 14px;
    border: 1px solid #f6dfbd;
    background: #fff8ee;
    border-radius: 10px;
  }
  .retain,
  .storage {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    font-size: 13px;
    color: var(--muted);
    gap: 8px;
    margin-top: 16px;
  }
  .retain input {
    accent-color: var(--accent);
  }
  .storage {
    justify-content: space-between;
  }
  .storage small {
    font-size: 13px;
  }
  .low {
    color: #b04c0d;
  }
  @media (max-width: 620px) {
    .totals {
      flex-wrap: wrap;
    }
    .intro {
      flex-wrap: wrap;
    }
  }
  .intake {
    margin-bottom: 14px;
  }
  .setup {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 10px;
    color: var(--muted);
    font-size: 13px;
  }
  .setup button {
    font-size: 13px;
  }
  .setup + div:not([hidden]) {
    border-top: 1px solid var(--border);
    margin-top: 8px;
  }

  nav,
  nav a,
  .totals {
    display: flex;
    align-items: center;
  }
  nav {
    gap: 14px;
    height: 100%;
    margin-right: auto;
    margin-left: 40px;
  }
  nav a {
    gap: 8px;
    height: 100%;
    padding: 3px 10px 0;
    border-bottom: 3px solid transparent;
    font-weight: 600;
    color: var(--muted);
  }
  nav a[aria-current],
  nav a:hover,
  .totals a:hover {
    color: var(--accent);
  }
  nav a[aria-current] {
    border-color: var(--accent);
  }
  .totals {
    gap: 20px;
    color: var(--muted);
    font-size: 14px;
  }
  .totals b {
    color: var(--accent);
    font-size: 17px;
  }
  .logout {
    color: var(--muted);
    font-weight: 600;
    font-size: 14px;
  }
  .utilities {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  @media (max-width: 1050px) {
    .bar {
      flex-wrap: wrap;
      height: auto;
      gap: 0;
      padding-top: 12px;
    }
    nav {
      order: 3;
      flex-basis: 100%;
      height: 50px;
      justify-content: space-around;
      gap: 4px;
      margin: 6px 0 0;
    }
    nav a {
      font-size: 14px;
      padding-inline: 3px;
      gap: 5px;
    }
    .totals {
      font-size: 12px;
      gap: 9px;
    }
    .totals b {
      font-size: 14px;
    }
  }
  @media (max-width: 490px) {
    .utilities {
      gap: 5px;
    }
    .utilities > :global(button) {
      font-size: 13px;
      padding: 8px;
    }
    .utilities > :global(button svg) {
      display: none;
    }
    .brand {
      font-size: 18px;
      gap: 6px;
    }
    nav svg {
      display: none;
    }
  }
  .choices {
    display: grid;
    grid-template-columns: 1fr 2fr 1.6fr;
    gap: 12px;
    margin: 15px 0 4px;
  }
  .choices label {
    min-width: 0;
    font-size: 13px;
    font-weight: 600;
    color: #505a74;
  }
  .choices select {
    display: block;
    width: 100%;
    margin-top: 4px;
    color: #222941;
    font-weight: 500;
    text-overflow: ellipsis;
  }
  .choices select:disabled {
    background: #f5f6fa;
    color: #7c859c;
  }
  .warning {
    color: #b95a23;
    display: block;
    overflow-wrap: anywhere;
    margin-top: 8px;
  }
  @media (max-width: 680px) {
    .choices {
      grid-template-columns: 1fr;
      gap: 8px;
    }
    .inputs .primary {
      flex: 1;
    }
    #new {
      display: flex;
      flex-direction: column;
    }
    .inputs {
      display: contents;
    }
    .inputs .primary {
      order: 4;
      margin-top: 12px;
    }
    .inputs .url {
      flex-basis: auto;
    }
  }
</style>
