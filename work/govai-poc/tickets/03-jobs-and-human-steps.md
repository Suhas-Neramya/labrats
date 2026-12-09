# 03: Jobs and human steps

Owner: Ashen

**What to build:** Contract 2 from the spec. A connector can start a job; the UI polls it and answers pending human steps (captcha_image, captcha_click, otp, confirm, payment_handoff) through the jobs HTTP API. The agent sees only status and a masked summary. The DoENETS lookup becomes a job, which replaces the in-memory pending-lookup maps. Jobs are stored through the storage layer.

**Blocked by:** 02

**Status:** done

- [x] The DoENETS exam lookup runs as a job end to end, with its captcha answered in the UI
- [x] Captcha answers and OTPs are never written to storage or returned to the agent (HTTP-seam test)
- [x] A job survives a backend restart
- [x] An agent tool reads the job status

Spec: [spec.md](../spec.md)
