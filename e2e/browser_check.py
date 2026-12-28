"""Open every page in a real browser and fail on anything the CSP blocks.

Unit tests cannot show that htmx and Alpine work under the app's Content
Security Policy; a browser can. This script signs in through the dev
stand-in, opens each page at desktop and phone width, and fails on any CSP
violation, console error or failed request. It checks the signed-in booking
page with and without JavaScript, the htmx success state, and protection from
double submission, while keeping the app's ordinary page and layout checks.
It also prints warnings, which never fail the check, for the habits that
docs/DESIGN.md asks pages to avoid. Add each new page to PAGES.

    DEV_DB="$(mktemp -d)/bookings.db" make run   # in one terminal, with disposable plans
    python3 e2e/browser_check.py http://127.0.0.1:8080

Needs: pip install playwright && playwright install chromium
"""

import re
import sys

from playwright.sync_api import Error as PlaywrightError
from playwright.sync_api import TimeoutError as PlaywrightTimeout
from playwright.sync_api import expect, sync_playwright

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8080").rstrip("/")
PAGES = [
    ("/", None),
    ("/privacy", None),
    ("/bookings", "staff@example.org|user"),
    ("/admin", "staff@example.org|user,admin"),
    ("/elements", None),
]
# Pages that must refuse, and show the app's error page while doing so.
REFUSED = {("/admin", "staff@example.org|user"): 403}
PAGES += list(REFUSED)
WIDTHS = [1280, 390]


def sign_in(page, identity):
    email, roles = identity.split("|")
    page.goto(BASE + "/dev/identity")
    page.fill("input[name=email]", email)
    page.fill("input[name=roles]", roles)
    page.click("form button")


def check_bookings_without_javascript(browser):
    """The ordinary signed-in booking form still saves without scripts."""
    problems = []
    ctx = browser.new_context(viewport={"width": 320, "height": 800}, java_script_enabled=False)
    page = ctx.new_page()
    sign_in(page, "staff@example.org|user")
    page.wait_for_load_state("networkidle")
    resp = page.goto(BASE + "/bookings")
    if resp is None or resp.status != 200:
        problems.append(f"/bookings without JavaScript answered {resp.status if resp else 'none'}")
        ctx.close()
        return problems
    current = page.locator('a[href="/bookings"][aria-current="page"]:visible')
    if not current.count():
        problems.append("The current /bookings link is hidden or missing at 320px without scripts")
    form = page.locator('form#new-plan[method="post"][action="/bookings#booking-actions"]')
    if not form.count() or not form.locator('input[name="attempt"]').input_value():
        problems.append("The booking form has no standard POST fallback or attempt key")
    else:
        marker = "Synthetic no-JavaScript sailing plan"
        page.select_option("#booking-day", "2027-01-16")
        page.locator(".booking-session").filter(has_text="Morning").click()
        page.fill('input[name="purpose"]', marker)
        form.get_by_role("button", name="Save this plan", exact=True).click()
        page.wait_for_load_state("networkidle")
        saved = re.fullmatch(re.escape(BASE) + r"/bookings#(plan-[1-9][0-9]*)", page.url)
        if not saved or marker not in page.locator("#booking-history #" + saved[1]).inner_text():
            problems.append(f"the no-JavaScript form did not return to the saved plan at {page.url}")
        history = page.locator("#booking-history")
        if marker not in history.inner_text() or "Active plan" not in history.inner_text():
            problems.append("the no-JavaScript POST did not show the owner's saved active plan")
    ctx.close()
    return problems

# Habits docs/DESIGN.md asks pages to avoid. Each is reported as a warning
# and never fails the check: the author may have a reason for the page.
DESIGN_JS = """(width) => {
  const out = [];
  const shown = el => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
  for (const a of document.querySelectorAll('.menu a')) {
    if (!shown(a)) continue;
    const s = getComputedStyle(a), lh = parseFloat(s.lineHeight) || parseFloat(s.fontSize) * 1.3;
    if (a.getBoundingClientRect().height - parseFloat(s.paddingTop) - parseFloat(s.paddingBottom) - parseFloat(s.borderBottomWidth) > lh * 1.5)
      out.push('the menu link "' + a.textContent.trim() + '" breaks across two lines');
  }
  const badges = [...document.querySelectorAll('main .badge')].filter(shown).length;
  if (badges > 12) out.push(badges + ' badges on one page; a column of states reads better as .status');
  const h1 = document.querySelectorAll('main h1').length;
  if (h1 !== 1) out.push(h1 + ' h1 headings; a page has exactly one');
  for (const t of document.querySelectorAll('main table'))
    if (!t.closest('.table-wrap')) out.push('a table outside .table-wrap, which cannot scroll on a phone');
  if (width >= 1024) {
    let widest = 0;
    for (const p of document.querySelectorAll('main p, main li, main dd')) {
      const text = p.textContent.trim();
      if (text.length < 160 || !shown(p)) continue;
      const lh = parseFloat(getComputedStyle(p).lineHeight) || 26;
      const lines = Math.max(1, Math.round(p.getBoundingClientRect().height / lh));
      if (lines > 1) widest = Math.max(widest, Math.round(text.length / lines));
    }
    if (widest > 85) out.push('a paragraph about ' + widest + ' characters wide; keep lines within the measure');
  }
  return out;
}"""


def main():
    problems = []
    warnings = []
    with sync_playwright() as p:
        browser = p.chromium.launch()
        pages = PAGES
        problems += check_bookings_without_javascript(browser)
        for width in WIDTHS:
            for path, identity in pages:
                ctx = browser.new_context(viewport={"width": width, "height": 900})
                page = ctx.new_page()
                if identity:
                    sign_in(page, identity)
                    page.wait_for_load_state("networkidle")
                seen = []
                page.on("console", lambda m: seen.append(f"console {m.type}: {m.text}") if m.type in ("error", "warning") else None)
                page.on("pageerror", lambda e: seen.append(f"page error: {e}"))
                page.on("requestfailed", lambda r: seen.append(f"request failed: {r.url} ({r.failure})"))
                resp = page.goto(BASE + path)
                page.wait_for_load_state("networkidle")
                want = REFUSED.get((path, identity), 200)
                if resp is None or resp.status != want:
                    seen.append(f"status {resp.status if resp else 'none'}")
                overflow = page.evaluate("document.documentElement.scrollWidth > window.innerWidth")
                if overflow:
                    seen.append("the page scrolls sideways")
                if want != 200:
                    # The browser logs the page's own refusal; that is the point.
                    seen = [s for s in seen if f"status of {want}" not in s]
                    if not page.locator("main h1").count():
                        seen.append("the refusal is not the app's error page")
                problems += [f"{path} at {width}px: {s}" for s in seen]
                if want == 200:
                    warnings += [f"{path} at {width}px: {w}" for w in page.evaluate(DESIGN_JS, width)]
                ctx.close()

        problems += check_wide_table(browser)
        problems += check_bookings_form(browser)
        browser.close()

    for line in warnings:
        print("WARN", line)
    for line in problems:
        print("FAIL", line)
    if problems:
        sys.exit(1)
    print(f"ok: {len(pages) * len(WIDTHS)} page views, the no-JavaScript booking fallback, the htmx success state and double-submit guard")


def check_wide_table(browser):
    """A table wider than a phone scrolls inside its .table-wrap, and never
    makes the page scroll sideways, even with a visually hidden label in a
    header cell. Such a label is positioned absolutely, and without a
    positioned wrapper it escapes the wrapper's scrolling and widens the
    page (clean-room round 4)."""
    ctx = browser.new_context(viewport={"width": 390, "height": 900})
    page = ctx.new_page()
    page.goto(BASE + "/elements")
    page.wait_for_load_state("networkidle")
    widened = page.evaluate(
        """() => {
            const table = document.querySelector('.table-wrap table');
            if (!table) return false;
            table.style.minWidth = '60rem';
            const label = document.createElement('span');
            label.className = 'visually-hidden';
            label.textContent = 'Actions';
            const th = document.createElement('th');
            th.scope = 'col';
            th.appendChild(label);
            table.querySelector('thead tr').appendChild(th);
            return true;
        }"""
    )
    problems = []
    if not widened:
        problems.append("/elements has no table inside .table-wrap to check")
    elif page.evaluate("document.documentElement.scrollWidth > window.innerWidth"):
        problems.append("/elements at 390px: a wide table with a visually hidden header label makes the page scroll sideways")
    ctx.close()
    return problems


def check_booking_navigation(page):
    """Check keyboard focus around navigation and long booking history."""
    problems = []
    page.set_viewport_size({"width": 320, "height": 480})
    page.evaluate("document.fonts.ready")
    if page.evaluate("document.documentElement.scrollWidth > innerWidth"):
        problems.append("the booking page scrolls sideways at 320px")
    page.focus("#booking-day")
    page.keyboard.press("Shift+Tab")
    page.evaluate("window.scrollTo(0, 0)")
    page.keyboard.press("Tab")
    if not page.evaluate("""async () => {
        await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
        const field = document.querySelector('#booking-day');
        const r = field.getBoundingClientRect();
        const tabs = document.querySelector('.tabbar');
        return document.activeElement === field &&
            r.top >= document.querySelector('.masthead').getBoundingClientRect().bottom &&
            r.bottom <= (tabs?.getBoundingClientRect().top || innerHeight);
    }"""):
        problems.append("Tab left the booking date partly hidden on a short phone")
    if page.evaluate("""() => {
        const top = document.querySelector('.to-top:not(.is-shown)');
        if (!top) return false;
        top.focus({preventScroll: true});
        return document.activeElement === top;
    }"""):
        problems.append("the hidden Top button is still available to keyboard users")
    if not page.evaluate("""() => {
        if (!document.body.classList.contains('native')) return true;
        const style = getComputedStyle(document.documentElement);
        const top = document.querySelector('.masthead').getBoundingClientRect().bottom;
        const bottom = document.querySelector('.tabbar')?.getBoundingClientRect().top || innerHeight;
        return parseFloat(style.scrollPaddingTop) >= top - 1 &&
               parseFloat(style.scrollPaddingBottom) >= innerHeight - bottom - 1;
    }"""):
        problems.append("native scroll padding leaves targets under navigation")

    page.set_viewport_size({"width": 1280, "height": 480})
    page.evaluate("""() => {
        const row = document.createElement('p');
        row.textContent = 'Synthetic sailing plan. '.repeat(500);
        document.querySelector('#booking-history').append(row);
        window.scrollTo(0, document.body.scrollHeight);
    }""")
    page.wait_for_selector(".to-top.is-shown", timeout=5000)
    if not page.evaluate("""() => {
        const top = document.querySelector('.to-top').getBoundingClientRect();
        const footer = document.querySelector('.footer').getBoundingClientRect();
        return top.top >= 0 && top.bottom <= footer.top;
    }"""):
        problems.append("Top is offscreen or covers the footer")

    if not page.evaluate("""() => {
        const main = document.querySelector('main');
        const workspace = document.createElement('div');
        workspace.style.containerType = 'inline-size';
        workspace.textContent = 'Sailing plans';
        main.replaceChildren(workspace);
        const box = workspace.getBoundingClientRect();
        const sidebar = document.querySelector('[data-nav="sidebar"] .masthead-nav');
        const edge = sidebar?.getBoundingClientRect().right || 0;
        if (box.left < edge - 1 || box.right > innerWidth || box.width < innerWidth / 2) return false;
        sidebar?.remove();
        const page = main.getBoundingClientRect();
        return Math.abs(page.left - (document.documentElement.clientWidth - page.right)) <= 1;
    }"""):
        problems.append("a contained booking history lost its space beside the navigation")
    page.set_viewport_size({"width": 390, "height": 900})
    return problems


def check_bookings_form(browser):
    """Check busy handling, single-submit protection, and owner-facing success."""
    problems = []
    ctx = browser.new_context(viewport={"width": 390, "height": 900})
    page = ctx.new_page()
    errors = []
    page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
    sign_in(page, "staff@example.org|user")
    page.wait_for_load_state("networkidle")
    page.goto(BASE + "/bookings")
    # The desktop width probe replaces the work area and removes the
    # sidebar. Keep it separate from the signed-in form and menu.
    navigation = ctx.new_page()
    navigation.goto(BASE + "/bookings")
    problems += check_booking_navigation(navigation)
    navigation.close()
    form = page.locator('form#new-plan[hx-post="/bookings"]')
    submit = form.get_by_role("button", name="Save this plan", exact=True)
    if form.get_attribute("hx-sync") != "#bookings:drop":
        problems.append("the booking form does not drop in-flight duplicates")
    page.select_option("#booking-day", "2027-01-16")
    page.locator(".booking-session").filter(has_text="Morning").click()
    marker = "Synthetic htmx sailing plan"
    page.fill('input[name="purpose"]', marker)
    notice = page.locator("#booking-notice")

    def positions():
        return form.locator('input[name="purpose"], button[type=submit]').evaluate_all(
            """els => els.map(el => {
                const {x, y, width, height} = el.getBoundingClientRect();
                return [x, y, width, height];
            })""")

    page.evaluate("document.fonts.ready")
    submit.scroll_into_view_if_needed()
    original = positions()
    attempt = form.locator('input[name="attempt"]')
    initial_attempt = attempt.input_value()
    history = page.locator("#booking-history").inner_html()
    for delay, message in (
        ("1", "Please try again in a few seconds."),
        ("60", "Please try again in 60 seconds."),
    ):
        before = len(errors)
        seen_requests = []

        def busy(route):
            seen_requests.append(route.request)
            if len(seen_requests) == 1:
                if not submit.is_disabled() or page.locator("#booking-history .booking-cancel-button:enabled").count():
                    problems.append("a plan action stayed enabled during a save")
                if not page.locator("#booking-purpose").is_editable():
                    problems.append("a save blocked editing the purpose")
                # A second submit event while the first request is pending
                # must be dropped by hx-sync instead of queued.
                page.evaluate("document.querySelector('form.booking-picker').requestSubmit()")
            route.fulfill(status=503, headers={"Retry-After": delay}, body="")

        page.route(BASE + "/bookings", busy)
        submit.click()
        expect(notice).to_have_text(message)
        expect(notice).to_be_visible()
        page.unroute(BASE + "/bookings", busy)
        if len(seen_requests) != 1:
            problems.append(f"a duplicate submission escaped the drop guard ({len(seen_requests)} requests)")
        for expected in (
            "Failed to load resource: the server responded with a status of 503 (Service Unavailable)",
            "Response Status Error Code 503 from /bookings, [object HTMLElement]",
        ):
            if expected in errors[before:]:
                del errors[errors.index(expected, before)]
        if page.locator("#booking-history").inner_html() != history:
            problems.append("the busy response changed the saved plans")
        if page.input_value('input[name="purpose"]') != marker:
            problems.append("the busy response changed the draft")
        if attempt.input_value() != initial_attempt:
            problems.append("the busy response lost the save attempt")
        if submit.is_disabled() or page.locator("#booking-history .booking-cancel-button:disabled").count():
            problems.append("a plan action stayed disabled after the request finished")
        if positions() != original:
            problems.append(f"Retry-After {delay} moved the controls")

    submit.click()
    expect(notice).to_contain_text("Your plan is saved.")
    expect(page.locator("#booking-history")).to_contain_text(marker)
    if "Active plan" not in page.locator("#booking-history").inner_text():
        problems.append("the owner-facing success state does not show an active saved plan")
    if page.input_value('input[name="purpose"]'):
        problems.append("the unchanged form draft was not cleared after saving")
    if attempt.input_value() == initial_attempt:
        problems.append("the saved plan reused the same attempt")
    if page.url != BASE + "/bookings":
        problems.append(f"htmx did not handle the save; the page moved to {page.url}")

    if positions() != original:
        problems.append("the receipt moved the save controls")
    notice.get_by_role("link", name=re.compile("^View plan ")).click()
    expect(page.locator(".booking-record:target")).to_contain_text(marker)

    if page.is_visible(".tabbar"):
        page.click('.tabbar [popovertarget="account"]')
        menu = page.locator("#account")
    else:
        page.click(".menu-button")
        menu = page.locator(".menu")
    action = BASE + "/_backbar/sign-out"
    page.route(action, lambda route: route.fulfill(
        content_type="text/html", body="<!doctype html><title>Done</title>"
    ), times=1)
    with page.expect_request(action, timeout=5000) as sent:
        menu.get_by_role("button", name="Sign out", exact=True).click()
    if sent.value.method != "POST":
        problems.append("Sign out did not submit the form")
    problems += [f"/bookings form: console error: {e}" for e in errors]
    ctx.close()
    return problems


if __name__ == "__main__":
    try:
        main()
    except PlaywrightTimeout as e:
        first = str(e).splitlines()[0]
        sys.exit(f"FAIL the browser waited too long: {first}\n"
                 f"Check that the app is running at {BASE} (make run), and that every page in PAGES "
                 "and every element the checks wait for still exists.")
    except PlaywrightError as e:
        first = str(e).splitlines()[0]
        sys.exit(f"FAIL the browser could not finish: {first}\nCheck that the app is running at {BASE} (make run).")
