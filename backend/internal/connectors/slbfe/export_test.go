package slbfe

import "time"

func NewClientAt(base string, now time.Time) *Client {
	c := newClientAt(nil, base)
	c.now = func() time.Time { return now }
	return c
}

const MaxBody = maxBody

var Parse = parse
