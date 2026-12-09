# 08: General browser worker

Owner: Rukshan

**What to build:** The browser adapter becomes a general Playwright worker: one script per site, a normal desktop browser User-Agent, and human steps (captcha image, click-through captcha, OTP) passed through jobs. The DoENETS browser mode runs on it.

**Blocked by:** 03

**Status:** done

- [x] DoENETS browser-mode tests pass on the worker
- [x] A second site script can be added without changing the worker core (shown with a stub site)
- [x] Human steps reach the UI through the jobs API (the worker serves them on `/jobs`; no backend code calls `/jobs` yet, the T03 DoENETS flow carries its captcha through `/lookups` on the same worker)

Spec: [spec.md](../spec.md)
