<script lang="ts">
  import { api, requestID, type Job, type Profile, type Video } from "./api";
  import { presets, sameRules, copyProfile } from "./profiles.svelte";
  import ProfilePicker from "./ProfilePicker.svelte";
  let {
    jobs,
    videos,
    language,
    scanning,
    defaultModel,
    submitted,
  }: {
    jobs: Job[];
    videos: Video[];
    language: string[];
    scanning: boolean;
    defaultModel: string;
    submitted: (id: number) => Promise<void>;
  } = $props();
  let dialog: HTMLDialogElement;
  let version = $state(0),
    model = $state(""),
    draft = $state<Profile>(),
    err = $state(""),
    busy = $state(false),
    token = "";
  let video = $derived(
    videos.find((v) => v.versions.some((t) => t.id === version)),
  );
  let source = $derived(video?.versions.find((t) => t.id === version));
  let profile = $derived(model ? (draft ?? presets.items[0]) : undefined);
  let existing = $derived(
    jobs.find(
      (j) =>
        j.version === version &&
        !j.models?.only &&
        j.models?.llm === model &&
        sameRules(profile, j.models?.profile),
    ),
  );
  export function show(id: number, from?: Job) {
    version = id;
    token = requestID();
    err = "";
    model =
      from?.models?.llm ??
      (language.includes(defaultModel) ? defaultModel : (language[0] ?? ""));
    draft = from?.models?.profile
      ? copyProfile(from.models.profile)
      : undefined;
    dialog.showModal();
  }
  async function submit() {
    busy = true;
    err = "";
    try {
      const id = await api<number>("versions/" + version + "/judge", {
        models: {
          request: token,
          llm: model,
          ai: !!model,
          profile,
          workflow: true,
        },
      });
      dialog.close();
      await submitted(id);
    } catch (e) {
      err = (e as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<dialog bind:this={dialog} aria-label="新增分析">
  <div class="heading">
    <h2>新增分析</h2>
    <button class="link" onclick={() => dialog.close()}>取消</button>
  </div>
  <p>{video?.title}</p>
  <small>T{version} · {source?.source || "等待逐字稿完成後自動開始"}</small>
  <label>
    判讀模型<select id="judge-model" bind:value={model} disabled={scanning}>
      {#each language as name}<option value={name}>{name}</option>{/each}
      {#if model && !language.includes(model)}<option value={model}>
          {model} · 未列出
        </option>{/if}
      <option value="">僅關鍵字比對</option>
    </select>
  </label>
  {#if model}<ProfilePicker bind:draft />{:else}<small>
      只比對剪輯與時間軸關鍵字，無需 AI 模型。
    </small>{/if}
  {#if existing}<p class="prior">
      相同設定已有 A{existing.id}　<a
        href={"#events/" + existing.id}
        onclick={() => dialog.close()}
      >
        查看現有版本 →
      </a>
    </p>{/if}
  {#if err}<p role="alert">{err}</p>{/if}
  <button
    class="primary"
    disabled={scanning || busy || !source}
    onclick={submit}
  >
    {existing ? "建立新版本" : source?.asset ? "建立分析任務" : "排入等待佇列"}
  </button>
</dialog>

<style>
  dialog {
    width: min(580px, 95vw);
  }
  p {
    font-weight: 600;
    overflow-wrap: anywhere;
    margin: 12px 0 5px;
  }
  .prior {
    font-size: 13px;
  }
  a {
    color: var(--accent);
  }
  select {
    display: block;
    width: 100%;
    margin-top: 5px;
  }
  .primary {
    width: 100%;
    margin-top: 16px;
  }
  p[role="alert"] {
    color: #ab4412;
    font-size: 14px;
  }
</style>
