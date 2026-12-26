import { test } from "node:test";
import ui from "./testdata/ui.zh-TW.json" with { type: "json" };
import assert from "node:assert/strict";
import {
  downloadInfo,
  percent,
  steps,
  summarize,
} from "../web/workProgress.ts";

test("automatic subtitles and a second analysis do not add ASR work", () => {
  const sub = {
    mode: "auto",
    state: "done",
    models: { only: true, asr: "Whisper" },
    stats: { source: ui.captions },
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
    stats: { source: ui.speech },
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
    stats: { source: ui.speech, ready: 3, total: 4 },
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

test("downloads use bytes only for the source step, even in auto mode", () => {
  const download = {
    bytes: 2 ** 20,
    total: 4 * 2 ** 20,
    bytesPerSecond: 2048,
    idleSeconds: 1,
  };
  const job = {
    mode: "auto",
    state: "running",
    models: { only: true },
    download,
  };
  const [source, asr] = steps(job);
  assert.equal(percent(source), 25);
  assert.equal(summarize([source]).progress, 25);
  assert.equal(asr.state, "blocked");
  assert.equal(percent(asr), undefined);
  assert.equal(downloadInfo(download).speed, "2.0 KiB/s");
  assert.match(
    downloadInfo({ ...download, estimated: true }).percentText,
    /25%/,
  );
  assert.notEqual(
    downloadInfo({ ...download, estimated: true }).percentText,
    "25%",
  );
});

test("unknown totals and stale reports do not show misleading numbers", () => {
  const download = { bytes: 12345, bytesPerSecond: 2048, idleSeconds: 30 };
  const info = downloadInfo(download);
  assert.equal(info.percent, undefined);
  assert.equal(info.percentText, "");
  assert.equal(info.speed, "");
  assert.equal(info.stalled, true);
  assert.equal(downloadInfo({ ...download, idleSeconds: 0 }).stalled, false);
});
