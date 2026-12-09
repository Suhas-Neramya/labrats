package slbfe

import "time"

// NewClientAt lets the registry tests point the client at a fixture server and
// fix its clock.
func NewClientAt(base string, now time.Time) *Client {
	c := newClientAt(nil, base)
	c.now = func() time.Time { return now }
	return c
}

const MaxBody = maxBody

var Parse = parse
