# /// script
# dependencies = ["playwright==1.66.1"]
# ///

"""Regression check for live analysis selection. Run after building web/dist.

Run with uv run tests/live_events.py and a Playwright Chromium installation.
Set CHROMIUM_PATH to use an existing browser. All requests use local fixtures.
"""

import os
from pathlib import Path
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright


DIST = Path(__file__).resolve().parents[1] / "web" / "dist"
BASE = "http://127.0.0.1:8787/"


def test_live_chapters():
    live = dict(
        id=2, mode="rejudge", title="直播分析", video=1, version=1, asset=0,
        state="running", stage="分析中", count=0, revision=1, vid="",
        models=dict(liveMinutes=10, llm="demo", ai=True, profile=dict(
            name="直播", rules=[], commands=True, chapters=True, highlights=True,
        )),
        stats=dict(duration=720, liveThrough=600, ready=3, total=3),
    )
    source = dict(live, id=1, mode="live", stage="追錄中",
                  models=dict(asr="speech", only=True, liveMinutes=10, after=2))
    other = dict(live, id=3, title="另一筆分析", version=2, models=dict(llm="demo"),
                 state="queued", asset=2)
    chapters = [dict(type="chapter", at=0, title="第一章", text="開場", precise=True)]
    live.update(count=1, markerCounts=dict(chapter=1, commands=0, highlight=0))
    failing = False
    calls = 0

    def respond(route):
        nonlocal calls
        path = urlsplit(route.request.url).path
        if path.startswith("/api/jobs/2/timeline"):
            calls += 1
            if failing:
                route.fulfill(status=503, json={"detail": "模擬網路錯誤"})
            else:
                route.fulfill(json=dict(**live["stats"], markers=chapters))
        elif path == "/api/jobs":
            route.fulfill(json=[other, live, source])
        elif path == "/api/videos":
            route.fulfill(json=[dict(id=1, title="直播", vid="", kind="live",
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
        expect(cards).to_have_text(["第一章"])
        tabs = page.locator("#workspace .switch button")
        tabs.filter(has_text="規則擷取").click()
        expect(cards).to_have_count(0)
        tabs.filter(has_text="章節時間軸").click()
        expect(page).to_have_url(BASE + "#events/2/chapter")

        # Enter from other pages without any explicit timeline tab.
        for location, selector, label in [
            ("#dashboard", "a.task:has-text('A2')", "章節時間軸"),
            ("#dashboard/1", ".live-pair a[href='#events/2']", "1 章"),
            ("#videos/1", ".branch[href='#events/2']", "1 章"),
            ("#events/3", ".job[href='#events/2']", "1 章"),
        ]:
            page.goto(BASE + location)
            link = page.locator(selector).first
            expect(link).to_contain_text(label)
            link.click()
            expect(page.locator("#workspace .meta")).to_contain_text("#2")
            expect(cards).to_have_text(["第一章"])
        # The sorted task list changes when another analysis starts.
        live.update(state="waiting", revision=2)
        other.update(state="running")
        expect(page.locator("#workspace .meta")).to_contain_text("等待後文")
        expect(cards).to_have_text(["第一章"])
        # A failed poll must keep content visible and retry without a new revision.
        failing = True
        live.update(state="running", revision=3)
        expect(page.locator("#workspace [role=status]")).to_contain_text("模擬網路錯誤")
        expect(cards).to_have_text(["第一章"])
        previous = calls
        failing = False
        chapters.append(dict(chapters[0], at=600, title="第二章"))
        expect(cards).to_have_text(["第一章", "第二章"], timeout=6500)
        assert calls > previous
        page.reload()
        expect(cards).to_have_text(["第一章", "第二章"])
        page.locator("nav #dashboard").click()
        page.locator("nav #events").click()
        expect(cards).to_have_text(["第一章", "第二章"])
        # The live asset is published before the final analysis is done.
        live.update(asset=1, state="queued", revision=4)
        expect(page.locator("#workspace .meta")).to_contain_text("排隊中")
        expect(cards).to_have_text(["第一章", "第二章"])
        live.update(state="done", count=2, stage="分析完成", revision=5)
        expect(page.locator("#workspace .meta")).to_contain_text("分析完成")
        expect(cards).to_have_text(["第一章", "第二章"])
        browser.close()


if __name__ == "__main__":
    test_live_chapters()
