import { test } from "node:test";
import assert from "node:assert/strict";
import { percent, steps, summarize } from "../web/workProgress.ts";

test("automatic subtitles and a second analysis do not add ASR work", () => {
  const sub = {
    mode: "auto",
    state: "done",
    models: { only: true, asr: "Whisper" },
    stats: { source: "自動字幕" },
  };
  assert.deepEqual(steps(sub), [{ kind: "source", state: "done" }]);
  const judge = {
    mode: "rejudge",
    state: "waiting",
    models: { profile: { commands: false, highlights: true, chapters: false } },
  };
  assert.deepEqual(
    steps(judge).map((x) => [x.kind, x.state]),
    [["highlight", "waiting"]],
  );
});

test("legacy discovery counts enabled passes even when zero events were found", () => {
  const legacy = {
    mode: "auto",
    state: "done",
    count: 0,
    stats: { source: "oMLX 語音" },
    models: { discover: true },
  };
  assert.deepEqual(
    steps(legacy).map((x) => x.kind),
    ["source", "asr", "commands", "highlight", "chapter"],
  );
  assert.ok(steps(legacy).every((x) => percent(x) === 100));
  assert.deepEqual(
    steps({ ...legacy, mode: "rejudge" }).map((x) => x.kind),
    ["commands", "highlight", "chapter"],
  );
});

test("partial analysis keeps finished and failed passes separate across pauses", () => {
  const job = {
    mode: "rejudge",
    state: "running",
    models: { profile: { commands: true, highlights: true, chapters: true } },
    sections: {
      commands: { state: "failed", ready: 1, total: 2 },
      chapter: { state: "done", ready: 0, total: 0 },
      highlight: { state: "running", ready: 1, total: 3 },
    },
  };
  assert.deepEqual(
    steps(job).map((x) => [x.state, percent(x)]),
    [
      ["failed", 50],
      ["running", 33],
      ["done", 100],
    ],
  );
  assert.deepEqual(
    steps({ ...job, state: "cancelled" }).map((x) => x.state),
    ["failed", "cancelled", "done"],
  );
});

test("audio acquisition, waiting ASR and active ASR are distinct", () => {
  const job = { mode: "audio", state: "running", models: { only: true } };
  assert.deepEqual(
    steps(job).map((x) => x.state),
    ["running", "blocked"],
  );
  const active = steps({
    ...job,
    stats: { source: "oMLX 語音", ready: 3, total: 4 },
  });
  assert.deepEqual(active.map(percent), [100, 75]);
  const summary = summarize([
    active[1],
    steps(job)[1],
    { kind: "asr", state: "failed" },
    { kind: "asr", state: "done" },
  ]);
  assert.deepEqual(summary, {
    active: 1,
    progress: 75,
    total: 4,
    done: 1,
    failed: 1,
    paused: 0,
    waiting: 1,
  });
});

test("open-ended streams never inherit a finite ASR percentage", () => {
  const live = steps({
    mode: "live",
    state: "running",
    stats: { ready: 10, total: 10 },
  });
  assert.equal(live.length, 1);
  assert.equal(live[0].kind, "live");
  assert.equal(percent(live[0]), undefined);
});
