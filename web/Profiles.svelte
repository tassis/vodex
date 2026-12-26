<script lang="ts">
  import { api, type Profile } from "./api";
  import {
    presets,
    loadProfiles,
    blankProfile,
    copyProfile,
  } from "./profiles.svelte";
  import Rules from "./Rules.svelte";
  let dialog: HTMLDialogElement;
  let draft = $state<Profile>(blankProfile()),
    msg = $state(""),
    busy = $state(false);
  export async function show() {
    await loadProfiles();
    pick(presets.items[0]);
    dialog.showModal();
  }
  function pick(p: Profile) {
    draft = copyProfile(p);
    msg = "";
  }
  async function save(remove = false) {
    if (remove && !confirm("刪除這份設定檔？舊結果與已排程的分析會保留。"))
      return;
    busy = true;
    try {
      const id = draft.builtin
        ? await api<number>("profiles/" + draft.id + "/default", {})
        : await api<number>(
            remove ? "profiles/" + draft.id + "/delete" : "profiles",
            draft,
          );
      await loadProfiles();
      pick(presets.items.find((p) => p.id === id) ?? presets.items[0]);
      msg = remove
        ? "已刪除"
        : draft.builtin
          ? "已設為新分析的預設設定檔"
          : "已儲存設定檔";
      dialog.scrollTop = 0;
    } catch (e) {
      msg = (e as Error).message;
      dialog.scrollTop = 0;
    } finally {
      busy = false;
    }
  }
</script>

<dialog bind:this={dialog} aria-label="分析設定檔">
  <div class="heading">
    <h2>分析設定檔</h2>
    <button class="link" onclick={() => dialog.close()}>完成</button>
  </div>
  <div class="actions">
    <select
      aria-label="選擇設定檔"
      value={draft.id}
      onchange={(e) =>
        pick(
          presets.items.find((p) => p.id === Number(e.currentTarget.value))!,
        )}
    >
      {#if !draft.id}<option value={0}>尚未儲存</option>{/if}
      {#each presets.items as p}<option value={p.id}>
          {p.name}{p.builtin ? " · 內建" : ""}{p.default ? " · 預設" : ""}
        </option>{/each}
    </select>
    <button onclick={() => pick(blankProfile())}>新增</button>
    <button
      onclick={() =>
        pick({
          ...draft,
          name: draft.name + " 副本",
          id: 0,
          builtin: false,
          default: false,
        })}
    >
      複製
    </button>
  </div>
  {#if !presets.items[0]?.default && presets.items.length}
    <p role="alert">
      預設設定檔已移除或無法讀取。請修復檔案或重新指定預設，才能從 API
      提交任務。
    </p>
  {/if}
  {#if msg}<p role="status">{msg}</p>{/if}
  {#if draft.builtin}
    <small class="info">
      這是唯讀的內建設定檔。按「複製」即可填寫共用 Prompt 與自訂規則。
    </small>
  {:else}
    <label>設定檔名稱<input bind:value={draft.name} /></label>
    <label class="toggle">
      <input
        type="checkbox"
        disabled={!!draft.id &&
          presets.items.some((p) => p.id === draft.id && p.default)}
        bind:checked={draft.default}
      />設為新分析的預設設定檔
    </label>
    <small>
      儲存會更新這份設定檔。已排程的任務和舊結果保留原設定。想保留兩份時，請先按「複製」。
    </small>
  {/if}
  <Rules bind:p={draft} readonly={draft.builtin} />
  {#if draft.builtin}
    {#if !draft.default}
      <footer>
        <button class="primary" disabled={busy} onclick={() => save()}>
          設為新分析的預設設定檔
        </button>
      </footer>
    {/if}
  {:else}
    <footer>
      <button class="primary" disabled={busy} onclick={() => save()}>
        儲存設定檔
      </button>
      {#if draft.id && !draft.default}<button
          disabled={busy}
          onclick={() => save(true)}
        >
          刪除
        </button>{/if}
    </footer>
  {/if}
</dialog>

<style>
  dialog {
    width: min(590px, 95vw);
  }
  .actions {
    margin-top: 15px;
    flex-wrap: wrap;
  }
  select {
    flex: 1;
    min-width: 130px;
  }
  .info {
    display: block;
    margin-top: 12px;
    color: var(--muted);
  }
  footer {
    position: sticky;
    bottom: -24px;
    display: flex;
    gap: 10px;
    padding: 12px 0;
    background: white;
    border-top: 1px solid var(--border);
  }
  p {
    color: var(--accent);
    font-size: 14px;
  }
</style>
