# Agency coverage

## Today

| Agency | Catalog status | What works |
| --- | --- | --- |
| Department of Examinations | Connected | A/L, O/L and Grade 5 result lookup with human CAPTCHA; public content |
| Inland Revenue Department | Connected (`ird-guides`) | Latest news and notices, public tax guides, and the due dates and tax calendar the IRD publishes. RAMIS (TIN, returns, payments) stays guidance-only |
| Sri Lanka Police | Listed only | Same |
| Registrar General's Department | Listed only | Same |

The 16 Department of Examinations sections:

- **Readable (12):** calendar, downloads, gallery, procurement notices, services, news, articles, evaluation reports, past papers, statistics, applications called, results released.
- **Protected lookup (1):** examination results.
- **Link only (3):** contact, Tell the Commissioner, other examination results.

## Inland Revenue Department

Source: the public pages of `https://www.ird.gov.lk` (SharePoint), read live in English, Sinhala or Tamil. No login, captcha or OTP. `robots.txt` returned 404 on 2026-12-09, so no rules apply. The connector never accepts a URL and returns only `https` links on `www.ird.gov.lk` or `eservices.ird.gov.lk`.

| Tool | Reads |
| --- | --- |
| `ird_list_notices` | The first page of News/Notices: heading, title, date as shown, official link |
| `ird_list_guides` | The guide and quick-link sections of the home page, and the Quick Guides page |
| `ird_get_deadlines` | The Upcoming Due Dates page, copied exactly, and the document links on the Tax Calendar page |

On 2026-12-09 the Upcoming Due Dates page still listed 2024 dates. The tool marks each published date that has passed and says so in its notice; it never calculates a due date. The current schedule is the Tax Calendar PDF it links to. RAMIS (`eservices.ird.gov.lk`) needs the taxpayer's own login and is not connected.

## Candidates

"Responded" means the homepage returned HTTP 200 to one request on 2026-11-30. It does not show that an API exists or that automated use is permitted. Confirm both with the agency before building.

| Priority | Agency | Possible scope | Checked |
| --- | --- | --- | --- |
| 1 | Disaster Management Centre | Warnings and situation reports | Responded |
| 1 | Department of Meteorology | Forecasts and warnings | Responded |
| 1 | Ministry of Education | Circulars and notices | Responded |
| 1 | University Grants Commission | Admissions and cut-off marks, which follow A/L results | HTTP 500 |
| 1 | Government portal (gov.lk) | Service directory and procedures | Responded |
| 2 | Registrar General | Certificate requirements, fees and forms | Responded |
| 2 | Registration of Persons | NIC requirements and forms | Responded |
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
