package vision

import (
	"testing"
	"time"
)

func TestLiveStatusExpiresAndNeverFollowsReassignment(t *testing.T) {
	var store liveStore
	key := liveKey{7, "first"}
	store.put(key, snapshot{State: "active", Seconds: 30, received: time.Now()})
	for _, other := range []liveKey{{8, "first"}, {7, "next"}} {
		if v := store.get(other); v.State != "offline" || v.Seconds != 0 {
			t.Fatal("leaked state")
		}
	}
	store.put(key, snapshot{State: "active", Seconds: 40, received: time.Now().Add(-11 * time.Second)})
	if v := store.get(key); v.State != "offline" || v.Seconds != 0 {
		t.Fatal("stale service")
	}
}
