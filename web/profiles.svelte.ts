import defaults from "../assets/prompts/zh-TW/defaultRules.json";
import { api, type Profile, type Rule } from "./api";
export const presets = $state<{ items: Profile[] }>({ items: [] });
export const colors = {
  purple: "紫",
  blue: "藍",
  green: "綠",
  orange: "橘",
  pink: "粉",
};
export const newRule = (): Rule => ({
  name: "",
  prompt: "",
  enabled: true,
  color: "purple",
  before: 3,
  after: 2,
  keywords: "",
});
function templates(p?: Profile): Rule[] {
  const base = {
    ...newRule(),
    before: p?.before ?? 3,
    after: p?.after ?? 2,
    enabled: p?.commands ?? true,
  };
  return defaults.map(({ name, prompt, color, suggestedKeywords }) => ({
    ...base,
    name,
    prompt,
    color,
    keywords: p && !p.full ? suggestedKeywords : "",
  }));
}
export function suggestion(name: string) {
  return defaults.find(
    (d) =>
      d.name === (name === "時間軸請求" ? "主播希望能幫忙紀錄時間點" : name),
  );
}
export function copyProfile(p: Profile): Profile {
  return { ...p, rules: p.rules?.map((r) => ({ ...r })) ?? null };
}
export function convert(p: Profile): Rule[] {
  const rules = templates(p);
  if (p.keywords || p.prompt || p.categories)
    rules.push({
      ...newRule(),
      name: "原有自訂條件",
      enabled: p.commands,
      keywords: p.full ? "" : p.keywords,
      prompt:
        [p.prompt, p.categories].filter(Boolean).join(" · ") ||
        "擷取與補充關鍵字相關的事件。",
      before: p.before,
      after: p.after,
    });
  return rules;
}
export async function loadProfiles() {
  presets.items = await api<Profile[]>("profiles");
}
export const blankProfile = (): Profile => ({
  id: 0,
  name: "新設定檔",
  default: false,
  rules: templates(),
  commands: true,
  full: true,
  prompt: "",
  categories: "",
  keywords: "",
  before: 3,
  after: 2,
  highlights: true,
  preference: "",
  threshold: "標準",
  chapters: true,
  detail: "標準",
  sharedPrompt: "",
  chapterPrompt: "",
});
export function brief(p: Profile) {
  const enabled = p.rules?.filter((r) => r.enabled);
  const n = enabled?.length;
  const filtered = enabled?.filter((r) => r.keywords.trim()).length ?? 0;
  return (
    [
      n != null
        ? n
          ? n +
            " 條規則 · " +
            (filtered === 0
              ? "全文判讀"
              : filtered === n
                ? "關鍵字預篩"
                : filtered + " 條預篩")
          : ""
        : p.commands
          ? "舊版指令"
          : "",
      p.sharedPrompt?.trim() ? "共用 Prompt" : "",
      p.highlights ? "精彩時刻" : "",
      p.chapters ? "章節 · " + p.detail : "",
    ]
      .filter(Boolean)
      .join(" / ") || "尚未選擇分析項目"
  );
}
export function sameRules(a?: Profile, b?: Profile) {
  if (!a || !b) return a === b;
  const effective = (p: Profile) =>
    Object.keys(blankProfile())
      .filter(
        (k) =>
          ![
            "id",
            "name",
            "default",
            ...(p.rules
              ? [
                  "commands",
                  "full",
                  "prompt",
                  "categories",
                  "keywords",
                  "before",
                  "after",
                ]
              : []),
          ].includes(k),
      )
      .map((k) =>
        k === "rules"
          ? p.rules?.map((r) =>
              Object.keys(newRule()).map((f) => r[f as keyof Rule]),
            )
          : (p[k as keyof Profile] ?? ""),
      );
  return JSON.stringify(effective(a)) === JSON.stringify(effective(b));
}
