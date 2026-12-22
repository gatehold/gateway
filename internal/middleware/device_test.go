package middleware

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/soajs/soajs.controller.go/internal/uaparser"
)

// withParser runs f with the device check's parser replaced.
func withParser(t *testing.T, p *uaparser.Parser, f func()) {
	saved := uaParser
	uaParser = p
	defer func() { uaParser = saved }()
	f()
}

// testdata/device.json was recorded from the Node.js gateway's securityDeviceCheck
// (soajs.controller mw/mt/utils.js) over device rules and User-Agents; a check that throws in
// Node.js is recorded as 164, the answer Node.js gives.
func TestDeviceCheckParity(t *testing.T) {
	raw, err := os.ReadFile("testdata/device.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name   string                 `json:"name"`
		Device map[string]interface{} `json:"device"`
		UA     string                 `json:"ua"`
		Code   int                    `json:"code"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	// the answers, not the speed: a generous bound, so a slow runner (the race detector) does not
	// turn a parse into 164
	withParser(t, uaparser.NewWithTimeout(4, 2048, 10*time.Second), func() {
		for _, c := range cases {
			if got := deviceCheck(c.Device, c.UA); got != c.Code {
				t.Errorf("%s / %.50q: got %d, want %d", c.Name, c.UA, got, c.Code)
			}
		}
	})
}

// A parse that runs past the bound answers 164, as a User-Agent that cannot be parsed.
func TestDeviceCheckTimeout(t *testing.T) {
	ua := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.6099.130 Safari/537.36"
	device := map[string]interface{}{"deny": []interface{}{map[string]interface{}{"family": "firefox"}}}
	// a tiny bound races with the parse (on one CPU the timer runs only once the parse yields):
	// new long User-Agents until one is interrupted
	withParser(t, uaparser.NewWithTimeout(1, 16, time.Nanosecond), func() {
		refused := false
		for i := 0; i < 50 && !refused; i++ {
			long := "Mozilla/5.0 (Windows NT 10.0; Win64; x64; " + strings.Repeat("rv", 200) + ") Chrome/120." + strconv.Itoa(i) + " Safari/537.36"
			refused = deviceCheck(device, long) == 164
		}
		if !refused {
			t.Error("no check answered 164")
		}
	})
	withParser(t, uaparser.NewWithTimeout(1, 16, 10*time.Second), func() {
		if got := deviceCheck(device, ua); got != 0 {
			t.Errorf("a generous bound: got %d, want 0", got)
		}
	})
}
