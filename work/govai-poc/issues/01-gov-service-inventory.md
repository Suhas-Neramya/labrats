# Government service inventory

Type: research
Status: resolved

## Question

For every target agency (docs/agencies.md P1-P3 list plus the diagram's IRD, Police, Registrar General, DMT, and any other high-demand gov.lk portals), what citizen services exist online? For each, how can they be reached: public JSON API, HTML pages, form plus captcha, login (which identity), payment? What volume or demand is there, and do robots.txt or terms of use forbid automation? Output a ranked table: agency, service, access method, auth, captcha, payment, difficulty (S/M/L), value.

## Answer

Findings: [research/01-gov-service-inventory.md](../research/01-gov-service-inventory.md). 38 services ranked.
- **Access:** almost no public APIs (only DMC RSS, and MoE, ETF and SLBFE WordPress JSON; Meteorology's API is disallowed without permission).
- **Auth:** most transactions need NIC plus a mobile OTP (DMT, passport, eBMD, railway); IRD, EPF and ETF use issued credentials; SLUDI is not live.
- **Captchas:** hCaptcha (doenets), reCAPTCHA (voters, railway), an image captcha (immigration).
- **Payments:** GovPay has no public API; eBMD uses an SMS link to LGPS.
- **Blocked:** police.lk robots.txt disallows all, and dmt.gov.lk blocks AI agents by name. So DMT and Police are guidance plus deep links only until permission is granted.
- **Best first connectors:**
  - DMC warnings
  - gov.lk directory
  - MoE circulars
  - SLBFE agency search
  - GN finder
  - DRP NIC info
  - IRD guides
  - eBMD certificates (the best "fill it for me" pilot)
  - Aswesuma status
