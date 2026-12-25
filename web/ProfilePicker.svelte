<script lang="ts">
  import { api, type Profile } from "./api";
  import {
    brief,
    loadProfiles,
    presets,
    sameRules,
    copyProfile,
  } from "./profiles.svelte";
  import Rules from "./Rules.svelte";
  let { draft = $bindable() }: { draft: Profile | undefined } = $props();
  let active = $derived(draft ?? presets.items[0]);
  let changed = $derived(
    draft &&
      !sameRules(
        draft,
        presets.items.find((p) => p.id === draft?.id),
      ),
  );
  let editing = $state(false),
    error = $state("");
  $effect(() => {
    if (!draft) editing = false;
  });
  async function save() {
    const name = prompt("另存為新的分析設定檔", active.name + " 副本");
    if (!name?.trim()) return;
    try {
      const id = await api<number>("profiles", {
        ...active,
        name,
        id: 0,
        revision: 0,
        builtin: false,
        default: false,
      });
      await loadProfiles();
      draft = copyProfile(presets.items.find((p) => p.id === id)!);
      error = "";
    } catch (e) {
      error = (e as Error).message;
    }
  }
</script>

{#if active}
  <div class="picker">
    <div class="pickrow">
      <label>
        分析設定檔
        <select
          value={active.id}
          onchange={(e) => {
            draft = copyProfile(
              presets.items.find(
                (p) => p.id === Number(e.currentTarget.value),
              )!,
            );
          }}
        >
          {#if !presets.items.some((p) => p.id === active.id)}<option
              value={active.id}
            >
              {active.name} · 歷史設定
            </option>{/if}
          {#each presets.items as p}<option value={p.id}>
              {p.name}{p.builtin ? " · 內建" : ""}{p.default ? " · 預設" : ""}
            </option>{/each}
        </select>
      </label>
      <button
        type="button"
        class="link"
        onclick={() => {
          if (!draft) draft = copyProfile(active);
          editing = !editing;
        }}
      >
        {editing ? "收合" : "調整本次設定"}
      </button>
    </div>
    <small>{brief(active)}{changed ? " · 本次已調整" : ""}</small>
    {#if editing && draft}
      <Rules bind:p={draft} />
      <div class="actions">
        <button type="button" onclick={save}>另存設定檔</button><button
          type="button"
          class="link"
          onclick={() => {
            draft = copyProfile(
              presets.items.find((p) => p.id === draft?.id) ?? presets.items[0],
            );
          }}
        >
          還原設定
        </button>
      </div>
    {/if}
    {#if error}<p role="alert">{error}</p>{/if}
  </div>{/if}

<style>
  .picker {
    border-top: 1px solid var(--border);
    margin: 14px 0;
    padding-top: 10px;
  }
  .pickrow {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
  }
  label {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 14px;
    font-weight: 600;
    flex-wrap: wrap;
    margin: 0;
    max-width: 100%;
  }
  select {
    padding: 7px 10px;
    max-width: 100%;
  }
  small {
    display: block;
    margin-top: 6px;
    color: var(--muted);
  }
</style>
