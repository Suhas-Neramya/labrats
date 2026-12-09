package dmc

import (
	"net/http"
	"net/url"
	"time"
)

const MaxBody = maxBody

func NewTestClient(base string, client *http.Client, now time.Time) *Client {
	u, err := url.Parse(base)
	if err != nil {
		panic(err)
	}
	c := newClient(client, u)
	c.now = func() time.Time { return now }
	return c
}

func TimeoutOf(c *Client) time.Duration { return c.http.Timeout }
