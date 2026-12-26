# /// script
# dependencies = ["playwright==1.66.1"]
# ///

"""Regression check for live analysis selection. Run after building web/dist.

Run with uv run tests/live_events.py and a Playwright Chromium installation.
Set CHROMIUM_PATH to use an existing browser. All requests use local fixtures.
"""

import json
import os
from pathlib import Path
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

UI = json.loads((Path(__file__).parent / "testdata/ui.zh-TW.json").read_text(encoding="utf-8"))

DIST = Path(__file__).resolve().parents[1] / "web" / "dist"
BASE = "http://127.0.0.1:8787/"


def test_live_chapters():
    live = dict(
        id=2, mode="rejudge", title="Live analysis", video=1, version=1, asset=0,
        state="running", stage="Analyzing", count=0, revision=1, vid="",
        models=dict(liveMinutes=10, llm="demo", ai=True, profile=dict(
            name="Live", rules=[], commands=True, chapters=True, highlights=True,
        )),
        stats=dict(duration=720, liveThrough=600, ready=3, total=3),
    )
    source = dict(live, id=1, mode="live", stage="Recording",
                  models=dict(asr="speech", only=True, liveMinutes=10, after=2))
    other = dict(live, id=3, title="Another analysis", version=2, models=dict(llm="demo"),
                 state="queued", asset=2)
    chapters = [dict(type="chapter", at=0, title="Chapter one", text="Opening", precise=True)]
    live.update(count=1, markerCounts=dict(chapter=1, commands=0, highlight=0))
    failing = False
    calls = 0

    def respond(route):
        nonlocal calls
        path = urlsplit(route.request.url).path
        if path.startswith("/api/jobs/2/timeline"):
            calls += 1
            if failing:
                route.fulfill(status=503, json={"detail": "Simulated network error"})
            else:
                route.fulfill(json=dict(**live["stats"], markers=chapters))
        elif path == "/api/jobs":
            route.fulfill(json=[other, live, source])
        elif path == "/api/videos":
            route.fulfill(json=[dict(id=1, title="Live", vid="", kind="live",
                                     versions=[dict(id=1, asset=0, producer=1, duration=0, lines=0)])])
        elif path == "/api/jobs/1/timeline":
            route.fulfill(json=dict(markers=[], ready=0, duration=720))
        elif path == "/api/config":
            route.fulfill(json={"configured": False})
        elif path == "/api/audio":
            route.fulfill(json={"items": [], "free": 2**32})
        elif path.startswith("/api/"):
            route.fulfill(json=[])
        elif path == "/" or path.startswith("/assets/"):
            route.fulfill(path=DIST / (path[1:] or "index.html"))
        else:
            route.fulfill(status=404)

    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"))
        page = browser.new_page()
        page.route("**/*", respond)
        page.goto(BASE + "#events")
        cards = page.locator(".eventOpen strong")
        expect(cards).to_have_text(["Chapter one"])
        tabs = page.locator("#workspace .switch button")
        tabs.filter(has_text=UI["rules"]).click()
        expect(cards).to_have_count(0)
        tabs.filter(has_text=UI["chapters"]).click()
        expect(page).to_have_url(BASE + "#events/2/chapter")

        # Enter from other pages without any explicit timeline tab.
        for location, selector, label in [
            ("#dashboard", "a.task:has-text('A2')", UI["chapters"]),
            ("#dashboard/1", ".live-pair a[href='#events/2']", UI["oneChapter"]),
            ("#videos/1", ".branch[href='#events/2']", UI["oneChapter"]),
            ("#events/3", ".job[href='#events/2']", UI["oneChapter"]),
        ]:
            page.goto(BASE + location)
            link = page.locator(selector).first
            expect(link).to_contain_text(label)
            link.click()
            expect(page.locator("#workspace .meta")).to_contain_text("#2")
            expect(cards).to_have_text(["Chapter one"])
        # The sorted task list changes when another analysis starts.
        live.update(state="waiting", revision=2)
        other.update(state="running")
        expect(page.locator("#workspace .meta")).to_contain_text(UI["waiting"])
        expect(cards).to_have_text(["Chapter one"])
        # A failed poll must keep content visible and retry without a new revision.
        failing = True
        live.update(state="running", revision=3)
        expect(page.locator("#workspace [role=status]")).to_contain_text("Simulated network error")
        expect(cards).to_have_text(["Chapter one"])
        previous = calls
        failing = False
        chapters.append(dict(chapters[0], at=600, title="Chapter two"))
        expect(cards).to_have_text(["Chapter one", "Chapter two"], timeout=6500)
        assert calls > previous
        page.reload()
        expect(cards).to_have_text(["Chapter one", "Chapter two"])
        page.locator("nav #dashboard").click()
        page.locator("nav #events").click()
        expect(cards).to_have_text(["Chapter one", "Chapter two"])
        # The live asset is published before the final analysis is done.
        live.update(asset=1, state="queued", revision=4)
        expect(page.locator("#workspace .meta")).to_contain_text(UI["queued"])
        expect(cards).to_have_text(["Chapter one", "Chapter two"])
        live.update(state="done", count=2, stage="Analysis complete", revision=5)
        expect(page.locator("#workspace .meta")).to_contain_text("Analysis complete")
        expect(cards).to_have_text(["Chapter one", "Chapter two"])
        browser.close()


if __name__ == "__main__":
    test_live_chapters()
