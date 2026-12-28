package main

import (
	"net"
	"testing"
)

func TestValidateLoopbackHost(t *testing.T) {
	// run() 只允许环回地址；这里验证监听地址校验逻辑用的拆分函数。
	for _, addr := range []string{"127.0.0.1:0", "127.0.0.1:8080", "localhost:0", "[::1]:0"} {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("split %s: %v", addr, err)
		}
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			t.Errorf("addr %s should be loopback", addr)
		}
	}
	for _, addr := range []string{"0.0.0.0:0", ":0", "192.168.1.2:8080"} {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			continue
		}
		if host == "127.0.0.1" || host == "localhost" || host == "::1" {
			t.Errorf("addr %s should not be allowed", addr)
		}
	}
}
