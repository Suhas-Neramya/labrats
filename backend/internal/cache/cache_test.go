package cache

import (
	"testing"
	"time"
)

func TestExpiryAndBound(t *testing.T) {
	c := New[int](200*time.Millisecond, 2)
	c.Set("a", 1)
	time.Sleep(30 * time.Millisecond)
	c.Set("b", 2)
	c.Set("c", 3)
	if _, ok := c.Get("a"); ok {
		t.Fatal("capacity exceeded")
	}
	if v, ok := c.Get("c"); !ok || v != 3 {
		t.Fatal("fresh value missing")
	}
	time.Sleep(300 * time.Millisecond)
	if _, ok := c.Get("c"); ok {
		t.Fatal("served an expired value")
	}
}
