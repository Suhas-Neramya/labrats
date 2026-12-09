# 01 Government service inventory

Research date: 2026-12-08. Source list: `docs/agencies.md` plus the agencies named in the brief and the gov.lk e-services directory (96 entries).

How it was checked:
- **HTTP**: one `curl` GET per URL from a Sri Lankan-unrelated host, browser user agent. "Live" means 200 on that day. `000` means timeout or connection refused.
- **robots.txt**: fetched for every main domain. "None" means no robots file (404 or SPA HTML).
- **Captcha / OTP**: grep of the page HTML and, for single-page apps, the main JS bundle. A bundle can hide a captcha that loads later, so "none seen" is not proof.
- **Auth and payment**: from official manuals, agency pages and news. Marked *unverified* where only press or third parties said it.
- I did not log in, submit any form, or call any undocumented JSON endpoint. Meteorology's `/api/` was not probed because its robots.txt disallows it.

Scales:
- **Value** 1 to 5: how many citizens need it and how painful it is today. 5 = millions a year or a queue problem.
- **Difficulty**: S = public read, no auth, no captcha (days). M = one form, captcha or OTP the citizen completes in our UI, or messy HTML/PDF (1 to 2 weeks). L = login, payment, writes or bookings, or needs an agency agreement (weeks to months, plus security review).
- **Score** = value / difficulty, with S=1, M=2, L=3.

## Ranked table

| # | Agency | Service | URL | Access | Auth | Captcha | Payment | Diff | Value | Score |
|---|---|---|---|---|---|---|---|---|---|---|
| 1 | Disaster Management Centre | Emergency warnings (RSS); situation, landslide and river-level reports | https://www.dmc.gov.lk/index.php?option=com_content&view=category&layout=blog&id=16&Itemid=237&format=feed&type=rss&lang=en | Public RSS (verified `application/rss+xml`); reports are HTML/PDF lists | None | None | None | S | 4 | 4.0 |
| 2 | gov.lk (GIC) | Service directory by category, e-services list (96), SMS services, web directory | https://www.gov.lk/ , http://www.gov.lk/government/eservices | HTML scrape | None | None | None | S | 3 | 3.0 |
| 3 | Ministry of Education | Circulars, notices, Grade 1 admission circular | https://moe.gov.lk/en/ | Public WordPress JSON (`/en/wp-json/wp/v2/posts` returns JSON) + PDFs | None | None | None | S | 3 | 3.0 |
| 4 | SLBFE | Valid licensed agency search; hot jobs | https://applications.slbfe.lk/feb/la/la_main.asp?&LID=1 | HTML form (classic ASP) | None | None seen | None | S | 3 | 3.0 |
| 5 | Ministry of Home Affairs | Find Grama Niladhari officer details | http://moha.gov.lk:8090/officerinfo/ | HTML form (HTTP only, port 8090) | None | None seen | None | S | 3 | 3.0 |
| 6 | Registration of Persons (DRP) | NIC requirements, forms, one-day service rules, ICAO photo studios | https://drp.gov.lk/en/other_service.php | HTML scrape | None | None | None | S | 3 | 3.0 |
| 7 | Inland Revenue (IRD) | Public tax guides, deadlines, notices | https://www.ird.gov.lk/ | HTML scrape (SharePoint; site now answers 200) | None | None | None | S | 3 | 3.0 |
| 8 | Registrar General (RGD) | Request certified copy of birth / marriage / death certificate (eBMD) | https://online.ebmd.rgd.gov.lk/ | Angular SPA form; officer review, then SMS payment link | No account. Name + NIC/passport + mobile, SMS PIN verify | None seen | Yes: LGPS (Lanka Government Payment Service) to Paycorp card gateway, 10-min session | M | 5 | 2.5 |
| 9 | Welfare Benefits Board | Aswesuma social registry: status, annual update, appeals | https://eservices.wbb.gov.lk/aswesuma/2025 | Laravel SPA | HH number + NIC from QR sheet (*per press, unverified*) | None seen | None | M | 5 | 2.5 |
| 10 | Department of Meteorology | Forecasts, district/city forecasts, warnings, marine, bulletins | https://meteo.gov.lk/ | React SPA backed by `/api` JSON. robots.txt **disallows `/api/`**; HTML needs JS render | None | None | None | M (S with agreement) | 4 | 2.0 |
| 11 | Election Commission | Check my voter registration (by NIC, year, district) | https://eservices.elections.gov.lk/pages/myVoterRegistration.aspx | ASP.NET WebForms | None for lookup (sign-in exists for other services) | Google reCAPTCHA in page | None | M | 4 | 2.0 |
| 12 | Department of Examinations | Certificate request (O/L, A/L), result verification | https://certificate.doenets.lk/ | SPA (content not readable without JS) | *Unverified*: NIC + mobile SMS | Unknown (main doenets site uses hCaptcha) | Yes, online (gateway not verified); soft copy only | M | 4 | 2.0 |
| 13 | Sri Lanka Police | Police clearance status check | https://eservices.police.lk/ClearanceCertificate/home.action | React SPA | NIC + passport no + certificate no (per ICTA docs) | None seen in bundle | None for status | M | 4 | 2.0 |
| 14 | University Grants Commission | Z-score cut-offs, student handbook, application window | https://ugc.ac.lk/ | HTML + PDFs. Root returned **HTTP 500** today; robots allows content paths | None | None | None | M | 4 | 2.0 |
| 15 | ETF Board | Claim application status; member balance | https://www.eservices.etfb.lk/member/loadClaimApplicationStatus | Java web app (**503** today) | Balance: username/password from paper form; SMS `ETFBLC <user>` to 1919 | Unknown | None | M (status) / L (balance) | 4 | 2.0 |
| 16 | Motor Traffic (DMT) / Provincial | Vehicle revenue licence renewal (eRL) | https://erl1.gov.lk/services/erl/es/erl/view/index.action (WP), https://web.erl2.gov.lk (other provinces, not reached) | Java web app | Vehicle no + insurance and emission records (*unverified detail*) | Unknown | Yes, online, convenience fee; site shows an error notice telling users to go to DS office | L | 5 | 1.7 |
| 17 | Motor Traffic (DMT) | Book appointment (licence, registration, one-day service) | https://dmtappointments.dmt.gov.lk/ | Web form | NIC + mobile OTP | None seen | Not at booking | L | 5 | 1.7 |
| 18 | Immigration & Emigration | Passport appointment booking | https://eservices.immigration.gov.lk/MakeAppointments/ | Web form | NIC + mobile OTP | None seen | Not at booking | L | 5 | 1.7 |
| 19 | Immigration & Emigration | Online travel document (passport) application | https://eservices.immigration.gov.lk/onlinetd/OnlineTD/ | Angular SPA | NIC + OTP (*unverified*) | Unknown | Yes (not verified which) | L | 5 | 1.7 |
| 20 | GovPay (LankaPay + GovTech) | Pay traffic fines and ~700 services in 50+ agencies | https://govpay.lk/en/ | No public checkout or API. Citizen pays inside bank / fintech app with org, service and reference number | Bank app login | n/a | Yes, Rs 15 fee | L | 5 | 1.7 |
| 21 | Sri Lanka Police | Police clearance application | https://eservices.police.lk/ClearanceCertificate/home.action | React SPA; uploads | NIC/passport, OTP (*unverified*) | None seen | Yes, card or mobile; Rs 5,100 from abroad | L | 4 | 1.3 |
| 22 | Inland Revenue (IRD) | RAMIS: TIN registration, return filing, payments | https://eservices.ird.gov.lk/Authentication/LoginEntry | ASP.NET | TIN + PIN | Unknown | Yes | L | 4 | 1.3 |
| 23 | EPF (CBSL) | Member balance / statement | https://epf.lk/?p=1107 | Login after paper registration | PIN issued by EPF Department | Unknown | None | L | 4 | 1.3 |
| 24 | Sri Lanka Railways | Seat reservation; schedule | https://seatreservation.railway.gov.lk/mtktwebslr/ ; schedule https://eservices.railway.gov.lk/schedule/searchTrain.action?lang=en (**timeout**) | Java web app (Mobitel) | NIC + mobile OTP | Google reCAPTCHA | Yes (card, LANKAQR) | L (booking) / M (schedule) | 4 | 1.3 |
| 25 | SLBFE | Migrant worker registration, complaints | https://services.slbfe.lk/main/logon | Web app | Account + OTP | Unknown | Yes (registration fee) | L | 4 | 1.3 |
| 26 | Department of Examinations | Online exam applications | https://onlineexams.gov.lk/ | Web app (live, not inspected) | *Unverified* | Unknown | Yes | L | 4 | 1.3 |
| 27 | Pensions | Pension application status by NIC, payment details | https://pensions.gov.lk/ | **Timeout** today; FAQ says NIC lookup under "Pensioner" | NIC (*unverified*) | Unknown | None | M | 3 | 1.5 |
| 28 | Central Bank | Exchange rates | https://www.cbsl.gov.lk/ | **HTTP 403** to us (WAF or geo block) | None | n/a | None | M | 3 | 1.5 |
| 29 | Utilities (CEB, LECO, NWSDB) | Bill calculator, instant bill pay by account no | https://payment.ceb.lk/instantpay , https://ebis.waterboard.lk/smartzone/English/OnlinePayments | Web forms | Account number | Unknown | Yes | M (calc) / L (pay) | 3 | 1.0-1.5 |
| 30 | Registrar of Companies | Company name search | https://eroc.drc.gov.lk/home/search | Angular SPA | None for search | Unknown | None | M | 2 | 1.0 |
| 31 | DRP | NIC verification for institutions (NIC LOOKUP) | https://drp.gov.lk/en/nicverification.php | B2B web service; written request to Commissioner General, per-request billing, holder consent | Agency agreement | n/a | Billed monthly | L | 3 | 1.0 |
| 32 | DRP | e-Payments for NIC services | https://eservices.drp.gov.lk/ | Web form | Unknown | Unknown | Yes, Commercial Bank Mastercard MPGS | L | 3 | 1.0 |
| 33 | Immigration & Emigration | Dual citizenship status; visa status | https://eservices.immigration.gov.lk/DualCitVisaStatus/index.faces , https://eservices.immigration.gov.lk/InfOVA/captcha.xhtml | JSF forms (both **timed out**) | Application no | Image captcha (InfOVA) | None | M | 2 | 1.0 |
| 34 | DMT | Last issued vehicle number by category | https://eservices.motortraffic.gov.lk/OngoingNo/loadHomeDmtOngoingNumber.action | HTML form | None | None | None | S | 1 | 1.0 |
| 35 | Foreign Affairs (Consular) | Document attestation incl. O/L, A/L certificates | https://consular.mfa.gov.lk/ | **HTTP 503** today | Account | Unknown | Yes | L | 3 | 1.0 |
| 36 | Department of Agriculture | Agricultural data API | https://www.apiweb.doa.gov.lk/?p=4502 | Keyed JSON API (docs page is a JS app; could not read terms) | API key | n/a | None | M | 2 | 1.0 |
| 37 | data.gov.lk | Open datasets | https://data.gov.lk/ | **Timeout** | None | n/a | None | M | 2 | 1.0 |
| 38 | Local government | Assessment tax, CMC payments | https://elgservices.gov.lk/citizen/index.html , https://eservice.colombo.mc.gov.lk/cmc-citizen-web/Payments/GoToPayOnline.action | Web forms | Assessment no | Unknown | Yes | L | 3 | 1.0 |
| -- | Department of Examinations | A/L, O/L, Grade 5 results | https://www.doenets.lk/examresults | SPA + API | Index no | hCaptcha (CSP lists hcaptcha.com) | None | Done | 5 | Connected |
| -- | ICTA / MODE | SLUDI digital ID (login for all of the above) | https://www.icta.lk/projects/digital-government/sludi | Not live. Pilot for government staff by end 2026, full rollout tied to vendor selection | n/a | n/a | n/a | n/a | 5 (future) | Watch |

## robots.txt and terms

| Domain | robots.txt | Effect on us |
|---|---|---|
| police.lk | `User-agent: *` `Disallow: /` | Main site forbids all crawling. eservices.police.lk has its own host; its robots.txt not fetched. Use police.lk guidance only by hand-curated summaries, or ask Police. |
| dmt.gov.lk | Cloudflare managed: `Content-Signal: search=yes, ai-train=no, use=reference`; explicitly `Disallow: /` for ClaudeBot, Claude-User, ChatGPT-User, Perplexity-User, Google-Agent, GPTBot and other AI agents | **Strongest signal against AI agents of any site checked.** Do not fetch dmt.gov.lk from GOVAI. dmtappointments and eservices.motortraffic subdomains not checked. |
| meteo.gov.lk | `Allow: /`, `Disallow: /api/` | HTML allowed, JSON API not. Ask the department for API access. |
| ceb.lk | `Crawl-delay: 30` | Throttle. |
| gov.lk, wbb.gov.lk | Empty `Disallow:` (allow all) | Fine. |
| moe.gov.lk, customs, waterboard, epf.lk, etfb.lk, mfa.gov.lk | Standard WordPress/Drupal admin blocks only | Content and WP JSON allowed. |
| ugc.ac.lk | Joomla defaults; blocks `/images/`, `/components/`, `/modules/` | Check where cut-off PDFs live before scraping. |
| doenets.lk, ird.gov.lk, eservices.ird, rgd.gov.lk, immigration, eta, drp, slbfe, railway, onlineexams | No robots.txt | No stated rule. Not permission either. |
| slpost.gov.lk | robots.txt returns 403 | Unknown. |

Terms of use: none of the checked portals publish terms that mention automated access. gov.lk shows only a copyright line. GovPay and eBMD/LGPS have payment terms (refunds, convenience fee non-refundable). No agency publishes an API licence except DOA (unreadable without JS). Treat every non-public flow as needing written consent, as `docs/agencies.md` already says.

## Notes by agency

**Inland Revenue.** Public site is back (200; agencies.md recorded 404). RAMIS needs TIN + PIN, both issued after registration; a citizen would have to give us those credentials, which we should not hold. Best near-term value: deadlines, guides, "do I need a TIN" eligibility in chat, then hand off to RAMIS.

**Sri Lanka Police.** Clearance certificate is the real demand (migrant workers, visas). Status check needs three numbers the citizen already has, which suits a human-in-the-loop form like the doenets one. police.lk robots.txt forbids all crawling. Tell IGP (`telligp.police.lk`) timed out.

**Registrar General.** eBMD is the best "do it for me" candidate: no account, only a phone PIN the citizen types, a human officer approves, and payment happens later from an SMS link the citizen opens. GOVAI can prefill the long form (district, DS, division, names, date) through conversation and hand the PIN step to the user. Source: RGD user manual v1.0 (March 2025, Inova IT Systems).

**DMT.** Appointment booking became mandatory for Narahenpita head office in Nov 2026, so demand is very high, but booking is a write with an OTP and the main domain blocks AI agents. Recommend guidance + deep link only. The new dmt.gov.lk SPA has routes `/driving-licence/apply`, `/vehicle-registration/apply`, `/vehicle-inspection/apply` that were not inspected further because of robots.txt.

**eRL (revenue licence).** Western Province on erl1.gov.lk, other provinces on web.erl2.gov.lk. Renewal is paid online. The WP page currently tells users to visit a DS office because of a system error. Uptake historically low (89k online of 5.7M). Good guidance target, bad automation target.

**Immigration.** Passport appointments (NIC + OTP), online TD application, dual citizenship, visa extension and ETA (foreigners) are online. Passport booking has a history of slot hoarding by agents, so any automation will face scrutiny. Guidance + deep link.

**DRP (NIC).** No citizen-facing status tracker. eServices only offers e-payments (Commercial Bank MPGS). The NIC LOOKUP web service exists for institutions under agreement with per-request billing; GOVAI could only use it as a contracted institution with consent, and that is a later-phase legal question. Backlog ~1.5M applications (Nov 2025), so "what do I bring, where do I go" guidance has value.

**EPF / ETF.** Both need accounts created through paper forms; no self-service signup found. ETF eservices returned 503. Only guidance is realistic now. etfb.lk exposes WP JSON for notices.

**GovPay.** No public API, no web checkout, no developer onboarding; only government organisations join (registration form + agreement with LankaPay). Citizens pay inside 14 bank and 6 fintech apps. GOVAI can tell users which org, service and reference number to enter. Being a payment channel would need a LankaPay agreement.

**Pensions.** Site timed out from here on every attempt. FAQ (via search) says application status can be looked up by NIC under "Pensioner". Dialog "Sri Lanka Pensions App" shows balances. Re-check from a Sri Lankan network.

**Welfare Benefits Board (Aswesuma).** 3.3M+ eligible applicants and 955k removed in the latest recertification (Nov 2026): high anxiety, high value. The portal is a JS app; inputs (HH number + NIC) come from press reports. Needs a browser-level check before design.

**Election Commission.** Voter lookup takes NIC, year and district, with reCAPTCHA. Same pattern as doenets: show the form, let the citizen solve the captcha.

**Department of Examinations (beyond results).** certificate.doenets.lk is the official certificate request route (O/L 2025 certificates are online-only per June 2026 notice); output is a soft copy. onlineexams.gov.lk handles exam applications. Neither inspected beyond the landing page.

**Meteorology and DMC.** DMC has a real RSS feed for emergency warnings: the cheapest useful connector in the list. Meteorology rebuilt its site as a React app on a private `/api`; robots.txt blocks it. Ask the department for permission; until then render public HTML pages.

**UGC.** Root returned 500 (same as agencies.md). Handbook PDFs are linked from news. Peak demand right after A/L results.

**Other high-demand portals found** (from the gov.lk e-services list): railway seat booking (NIC + OTP + reCAPTCHA + payment, Mobitel-run), utility bill pay (CEB, LECO, NWSDB), local-government assessment tax, Grama Niladhari finder, postal code lookup, company name search, Customs HS code finder, retail price dashboard (DCS), HARTI food prices.

## Could not verify

- pensions.gov.lk, data.gov.lk, documents.gov.lk (HTTPS), sludi.gov.lk, telligp.police.lk, eservices.slbfe.lk, erl.gov.lk, eservices.railway.gov.lk, Immigration InfOVA and DualCit pages: timeout or refused from this host. May be IP or geo filtering.
- cbsl.gov.lk: 403. consular.mfa.gov.lk and eservices.etfb.lk: 503.
- Exact auth and captcha on SPA portals (police clearance application, certificate.doenets.lk, eservices.wbb.gov.lk, onlineexams.gov.lk, Online TD) without running a browser.
- Whether eRL online renewal currently works (page shows an error notice).
- Robots.txt of subdomains: eservices.police.lk, dmtappointments.dmt.gov.lk, eservices.motortraffic.gov.lk.
- DOA API terms and key process (docs page is client-rendered).
- Fees quoted come from press or manuals and may be out of date.

## Sources

- RGD eBMD user manual: https://www.rgd.gov.lk/web/images/ebmd/UserManual/User%20Manual_eBMD%20Local%20Online%20Portal.pdf
- RGD eBMD page: https://rgd.gov.lk/web/index.php/en/e-services/e-bmd
- gov.lk e-services list: http://www.gov.lk/government/eservices
- Immigration services: https://www.immigration.gov.lk/index_e.php
- DRP other services: https://drp.gov.lk/en/other_service.php
- GovPay FAQ: https://govpay.lk/en/faq ; traffic fines rollout: https://govpay.lk/en/news/govpay-online-traffic-fine-payment-system-achieves-islandwide-rollout
- DMT appointments news: https://www.newswire.lk/2026/10/31/dmt-reintroduces-online-appointment-system-from-november-2/
- eRL: https://icta.lk/projects/digital-government/electronic-revenue-licence-system-erl
- Police clearance (ICTA): https://www.sundaytimes.lk/online/news-online/police-clearance-certificates-now-in-4-5-days-through-online-system/2-1021039 ; https://www.police.lk/?p=21493
- EPF e-service: https://epf.lk/?p=1107 ; ETF e-services: https://etfb.lk/e-services/
- Pensions FAQ: https://pensions.gov.lk/index.php/en/faqs/decentralized
- Elections eServices: https://www.adaderana.lk/news/120468/election-commission-expands-eservices-for-voter-access
- Aswesuma: https://www.adaderana.lk/news/114481/welfare-benefits-board-issues-notice-to-aswesuma-beneficiaries
- DoE certificates: https://sundaytimes.lk/online/news-online/exams-department-launches-online-mechanism-to-request-for-g-c-e-ol-al-certificates/2-1091242
- SLUDI status: https://www.biometricupdate.com/202609/sri-lanka-targets-year-end-digital-id-pilot-as-funding-talks-with-india-continue
- Railway reservations: https://seatreservation.railway.gov.lk/mtktwebslr/faq
- UGC cut-offs: https://newsfirst.lk/2026/08/01/ugc-releases-university-admission-cut-off-marks
- RAMIS: https://www.dailymirror.lk/print/news-features/Tax-Registration-is-vital-for-enhancing-tax-compliance/131-310595
