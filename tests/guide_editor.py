# /// script
# dependencies = ["playwright==1.66.1"]
# ///
"""Run with uv run tests/guide_editor.py. All files and requests are local."""

import json
import os
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory

from playwright.sync_api import expect, sync_playwright

UI = json.loads((Path(__file__).parent / "testdata/ui.zh-TW.json").read_text(encoding="utf-8"))


def test_guide_editor():
    root = Path(__file__).resolve().parents[1]
    with TemporaryDirectory() as folder, sync_playwright() as pw:
        source = Path(folder) / "guide.html"
        source.write_bytes(subprocess.check_output(
            ["go", "run", "tests/testdata/guide.go"], cwd=root))
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"))
        page = browser.new_page(offline=True)
        errors = []
        page.on("pageerror", lambda exc: errors.append(str(exc)))
        page.on("console", lambda msg: errors.append(msg.text) if msg.type == "error" else None)
        page.goto(source.as_uri())
        find = page.locator
        rows = find(".draft-row")
        picks = find("article:visible .pick input")
        tabs = find(".tabs button")
        expect(picks).to_have_count(2)
        find(".search input").fill("match")
        expect(picks).to_have_count(1)
        picks.check()
        find(".search input").fill("")
        tabs.last.click()
        picks.check()
        expect(rows).to_have_count(2)
        # Same start time, distinct analysis results.
        expect(find(".timestamp").first).to_have_value("01:02:03")
        find(".title").first.fill("My chapter")
        find(".draft-row summary").first.click()
        find(".restore").first.click()
        expect(find(".title").first).to_have_value("Second match")
        find(".title").first.fill("My chapter")
        find(".draft-row summary").last.click()
        find(".focus-time").last.click()
        expect(find(".timestamp").last).to_have_value("01:02:20")
        find(".category").last.fill("Requests")
        find(".notes").last.fill("Custom summary")
        find(".include").last.check()
        find("#merge").click()
        for checkbox in find(".merge-pick input").all():
            checkbox.check()
        find("#merge").click()
        expect(rows).to_have_count(1)
        expect(find(".title")).to_have_value(UI["mergedTitle"])
        find("#preview").click()
        merged = find("#output").input_value()
        assert "Custom summary" in merged and "Final round" not in merged
        find("#close-preview").click()
        find("#undo").click()
        expect(rows).to_have_count(2)

        find("#add").click()
        unsafe = '</div><script>alert(1)</script><img src=x> & "test"'
        find(".title").last.fill(unsafe)
        find(".timestamp").last.fill("1:65")
        find("#preview").click()
        expect(find("#comment")).not_to_be_visible()
        expect(find(".issue").last).to_be_visible()
        find(".timestamp").last.fill("2:20")
        find(".timestamp").last.blur()
        expect(find(".title").first).to_have_value(unsafe)
        find("#preview").click()
        find("#intro").fill("Intro")
        find("#outro").fill("Outro")
        text = find("#output").input_value()
        assert text == ("Intro\n\n00:02:20 " + unsafe +
                        "\n01:02:03 My chapter\n01:02:20 Save this replay\nCustom summary\n\nOutro"), text
        find("#grouped").check()
        grouped = find("#output").input_value()
        assert "Requests\n01:02:20" in grouped and "Final round" not in grouped
        page.evaluate("""Object.defineProperty(navigator, "clipboard", {
          value: {writeText: async value => window.copied = value}
        })""")
        find("#copy").click()
        assert page.evaluate("window.copied") == grouped
        find("#close-preview").click()
        find(".search input").fill("nothing matches")

        # Saving must keep the original unfiltered guide and its CSP intact.
        for i in range(2):
            with page.expect_download() as pending:
                find("#save").click()
            saved = Path(folder) / f"draft-{i}.html"
            pending.value.save_as(saved)
            page.goto(saved.as_uri())
            expect(find(".title").first).to_have_value(unsafe)
            expect(rows).to_have_count(3)
            expect(picks).to_have_count(2)
            expect(picks.last).to_be_checked()
            expect(find("article:visible h3").last).to_have_text("Second match")
            expect(find("script")).to_have_count(1)
            expect(find("img")).to_have_count(0)
            find("#preview").click()
            expect(find("#output")).to_have_value(grouped)
            find("#close-preview").click()

        page.set_viewport_size({"width": 375, "height": 760})
        find("#open-editor").click()
        expect(rows.last).to_be_visible()
        assert page.evaluate("document.documentElement.scrollWidth <= window.innerWidth")
        find(".source").last.click()
        expect(picks).to_have_count(1)
        expect(picks).to_be_checked()
        expect(find("article:visible .focus")).to_have_attribute(
            "href", "https://youtu.be/abcdefghijk?t=3740")
        assert not errors, errors
        static = browser.new_page(java_script_enabled=False, offline=True)
        static.goto(saved.as_uri())
        expect(static.locator("article:visible")).to_have_count(4)
        expect(static.locator("#editor")).not_to_be_visible()
        browser.close()


if __name__ == "__main__":
    test_guide_editor()
