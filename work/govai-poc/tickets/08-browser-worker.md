# 08: General browser worker

Owner: Rukshan

**What to build:** The browser adapter becomes a general Playwright worker: one script per site, a normal desktop browser User-Agent, and human steps (captcha image, click-through captcha, OTP) passed through jobs. The DoENETS browser mode runs on it.

**Blocked by:** 03

**Status:** in progress

- [ ] DoENETS browser-mode tests pass on the worker
- [ ] A second site script can be added without changing the worker core (shown with a stub site)
- [ ] Human steps reach the UI through the jobs API

Spec: [spec.md](../spec.md)
