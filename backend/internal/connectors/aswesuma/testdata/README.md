# Fixtures

All files here are hand-written. None is a recorded response, and none holds a real person's data.

- `household_search_form.html` follows the structure of the public GET page at `iwms.wbb.gov.lk/household/search`, trimmed, with a dummy `_token`.
- `search_found.html` and `search_not_found.html` are SYNTHETIC. The real result markup has not been recorded; the structure (`dl.household-details`, `.alert`) is an assumption from the page's JavaScript field names. Re-record the shape by hand from a Sri Lankan network with a consented test record, redact it, and update `parse.go` to match. Until then the parser fails closed (`ErrPageChanged`) on anything else.
- `search_unknown.html` is a page with neither result nor token.
