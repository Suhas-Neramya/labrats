package aswesuma

// NewTestAdapter builds an adapter whose client talks to the test portal at url.
func NewTestAdapter(c *Client, url string) *Adapter {
	c.baseURL = url
	return New(c)
}
