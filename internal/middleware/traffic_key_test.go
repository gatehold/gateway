package middleware

import (
	"encoding/json"
	"os"
	"testing"
)

// The throttling client keys of soajs.controller mw/traffic/key.js, for the same inputs
// (testdata/throttle_key_vectors.json is test/unit/mw/traffic/key_vectors.json there).
func TestThrottleClientKeyVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/throttle_key_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		In  string `json:"in"`
		Key string `json:"key"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) == 0 {
		t.Fatal("no vectors")
	}
	for _, v := range vectors {
		if got := throttleClientKey(v.In); got != v.Key {
			t.Errorf("%q: %q, want %q", v.In, got, v.Key)
		}
	}
}

// An IPv6 client is throttled by its /64: the public strategy allows 2 calls by IP.
func TestTraffic_IPv6By64(t *testing.T) {
	reg := throttlingRegistry(nil)
	models := memoryModels()
	for _, ip := range []string{"2a02:1:2:3::1", "2A02:0001:0002:0003:ffff:0:0:2"} {
		if rec := runTraffic(t, reg, models, true, ip, "svc", "/a", nil); rec.Code != 299 {
			t.Fatalf("%s: %d", ip, rec.Code)
		}
	}
	if rec := runTraffic(t, reg, models, true, "2a02:1:2:3:4:5:6:7", "svc", "/a", nil); rec.Code != 429 {
		t.Fatalf("third call of the /64: %d", rec.Code)
	}
	// another /64 has its own counter
	if rec := runTraffic(t, reg, models, true, "2a02:1:2:4::1", "svc", "/a", nil); rec.Code != 299 {
		t.Errorf("other /64: %d", rec.Code)
	}
	// IPv4 addresses still count one by one
	for _, ip := range []string{"10.0.0.1", "10.0.0.1", "10.0.0.2"} {
		if rec := runTraffic(t, reg, models, true, ip, "svc", "/a", nil); rec.Code != 299 {
			t.Errorf("%s: %d", ip, rec.Code)
		}
	}
}
