package aswesuma

// SetBaseURL points the client at a test portal.
func (c *Client) SetBaseURL(u string) { c.baseURL = u }

// NewTestAdapter builds an adapter whose client talks to the test portal at url.
func NewTestAdapter(c *Client, url string) *Adapter {
	c.baseURL = url
	return New(c)
}
