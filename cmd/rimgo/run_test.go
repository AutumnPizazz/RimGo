package main

import (
	"strings"
	"testing"
)

// 非环回地址必须被拒绝，不能只监听 0.0.0.0。
func TestRunRejectsNonLoopback(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0", ":0", "192.168.1.5:8080"} {
		err := run(addr, true, t.TempDir())
		if err == nil {
			t.Errorf("addr %s should be rejected", addr)
			continue
		}
		if !strings.Contains(err.Error(), "环回") && !strings.Contains(err.Error(), "loopback") {
			t.Errorf("unexpected error for %s: %v", addr, err)
		}
	}
}

func TestRunRejectsBadAddr(t *testing.T) {
	if err := run("not-an-addr", true, t.TempDir()); err == nil {
		t.Error("malformed addr should fail")
	}
}
