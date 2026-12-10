# Agency coverage

## Today

| Agency | Catalog status | What works |
| --- | --- | --- |
| Department of Examinations | Connected | A/L, O/L and Grade 5 result lookup with human CAPTCHA; public content |
| gov.lk (Government Information Centre) | Connected | Service categories, services by category and the e-services list, each with its official link. Read live from the public HTML pages at `https://www.gov.lk/` (`/`, `/services?service=<id>`, `/government/eservices`, with `lang=en`, `si` or `ta`). Only `https://www.gov.lk` is called; `https://gov.lk` fails the TLS name check. No login, captcha or personal data. Links are returned as gov.lk publishes them, so some are `http`; a link without a scheme is dropped |
| Department for Registration of Persons | Connected | NIC requirements, fees and issuing rules per service; other services; forms |
| Inland Revenue Department | Listed only | Generic guidance; credentials can be stored but nothing uses them |
| Inland Revenue Department | Connected (`ird-guides`) | Latest news and notices, public tax guides, and the due dates and tax calendar the IRD publishes. RAMIS (TIN, returns, payments) stays guidance-only |
| Ministry of Education | Connected (`moe-circulars`) | Latest circulars and notices, searchable by title words, each with its number, issue date and official PDF links (Sinhala, Tamil, English) from the site's public WordPress JSON API |
| Disaster Management Centre | Connected (`dmc-warnings`) | Emergency warnings and news and situation updates from the DMC's public RSS feeds, filtered by district |
| Sri Lanka Police | Listed only | Same |
| Registrar General's Department | Built, not yet connected (`ebmd-certificate-copy`) | Certified copy of a birth, marriage or death certificate through the browser worker: the person fills a form (NIC and phone protected), types the PIN the portal texts, and confirms. Ends at submitted, awaiting officer approval; the Department texts a payment link and the official page is linked as guidance. Portal labels are a fixture mimic until it is checked once from a Sri Lankan network |

The 16 Department of Examinations sections:

- **Readable (12):** calendar, downloads, gallery, procurement notices, services, news, articles, evaluation reports, past papers, statistics, applications called, results released.
- **Protected lookup (1):** examination results.
- **Link only (3):** contact, Tell the Commissioner, other examination results.

The Department for Registration of Persons connector reads public pages of [drp.gov.lk](https://drp.gov.lk/) live, in English, Sinhala or Tamil:

- **NIC services (5):** first NIC, lost NIC, amendment, dual citizens, one day service, from [normal.php](https://drp.gov.lk/en/normal.php). Tools `drp_list_nic_services` and `drp_get_nic_requirements`.
- **Other services:** English translation of an NIC, number verification letters, NICs of deceased persons and similar, from [other_service.php](https://drp.gov.lk/en/other_service.php). Tool `drp_list_other_services`.
- **Forms:** application forms, guidelines and acts, from [downloads.php](https://drp.gov.lk/en/downloads.php). Tool `drp_list_forms`.

The pages need no login, captcha or OTP; they answered plain requests with a desktop browser User-Agent on 2026-12-09. Tools never take an NIC number or a URL, and nothing is submitted: applications go in person through a certifying officer. The plan for `drp-nic-info` lists the first-NIC requirements copied from the site on 2026-12-09; a test checks them against the saved page. NIC verification for institutions and NIC e-payments stay listed only.
## Inland Revenue Department

Source: the public pages of `https://www.ird.gov.lk` (SharePoint), read live in English, Sinhala or Tamil. No login, captcha or OTP. `robots.txt` returned 404 on 2026-12-09, so no rules apply. The connector never accepts a URL and returns only `https` links on `www.ird.gov.lk` or `eservices.ird.gov.lk`.

| Tool | Reads |
| --- | --- |
| `ird_list_notices` | The first page of News/Notices: heading, title, date as shown, official link |
| `ird_list_guides` | The guide and quick-link sections of the home page, and the Quick Guides page |
| `ird_get_deadlines` | The Upcoming Due Dates page, copied exactly, and the document links on the Tax Calendar page |

On 2026-12-09 the Upcoming Due Dates page still listed 2024 dates. The tool marks each published date that has passed and says so in its notice; it never calculates a due date. The current schedule is the Tax Calendar PDF it links to. RAMIS (`eservices.ird.gov.lk`) needs the taxpayer's own login and is not connected.

## Ministry of Education

Source: the public WordPress JSON API of `https://moe.gov.lk/en/wp-json/wp/v2`, read live with plain GETs. No login, captcha or OTP. `robots.txt` on 2026-12-09 only disallows `/wp-admin/`. The connector never accepts a URL; it returns only `https://moe.gov.lk` page links and PDF uploads.

| Tool | Reads |
| --- | --- |
| `moe_list_circulars` | The `circulars` post type, newest first, optionally searched by title words: title, circular number, issue date, page link, and PDF links per language. File fields hold attachment ids, which one `media` request resolves; a language the ministry did not upload is left out |

Titles come back in the language the ministry published them in, often Sinhala. Circular numbers are copied exactly, such as `16/2017(ii)`.

## Disaster Management Centre

Source: the public RSS feeds of `https://www.dmc.gov.lk` (Joomla), read live with a plain GET, in English, Sinhala or Tamil. No login, captcha or OTP. The connector never accepts a URL and returns only `https` links on `www.dmc.gov.lk`.

| Tool | Reads |
| --- | --- |
| `dmc_list_warnings` | The Emergency Warnings feed (category 16): title, date, official link, plain-text summary |
| `dmc_list_updates` | The News & Events feed (category 8), where situation reports and public advisories appear |

The district filter takes one of the 25 districts and keeps items whose English title or summary names it as a whole word; items written only in Sinhala or Tamil can be missed, and the notice says so. On 2026-12-09 the Emergency Warnings feed had no items. An empty list never means an area is safe: the notice sends users to the official site and the 117 hotline. Landslide, river-level and situation reports published as pages or PDFs are not read.

## Candidates

"Responded" means the homepage returned HTTP 200 to one request on 2026-11-30. It does not show that an API exists or that automated use is permitted. Confirm both with the agency before building.

| Priority | Agency | Possible scope | Checked |
| --- | --- | --- | --- |
| 1 | Disaster Management Centre | Warnings and situation reports | Responded |
| 1 | Department of Meteorology | Forecasts and warnings | Responded |
| 1 | University Grants Commission | Admissions and cut-off marks, which follow A/L results | HTTP 500 |
| 1 | Government portal (gov.lk) | Service directory and procedures | Responded |
| 2 | Registrar General | Certificate requirements, fees and forms | Responded |
| 2 | Immigration and Emigration | Passport and visa requirements | Responded |
| 2 | Motor Traffic | Licence and vehicle procedures | Responded |
| 2 | Sri Lanka Police | Clearance certificate procedure | Responded |
| 2 | Foreign Employment Bureau | Licensed agencies, procedures | Responded |
| 2 | Department of Agriculture | Agricultural data from its [keyed JSON API](https://www.apiweb.doa.gov.lk/?p=4502) | Found by search, not called |
| 2 | Central Bank | Exchange rates | HTTP 403 |
| 2 | data.gov.lk | Open datasets; many have no stated licence | No connection |
| 3 | EPF, GovPay | Balances and payments | Responded |
| 3 | Vehicle revenue licence | Renewals | Not checked |

Priority 1 is public information that needs no personal data. Priority 2 starts with public guidance or data. Priority 3 needs agency agreements, real user accounts and a security review.
