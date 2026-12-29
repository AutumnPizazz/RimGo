package server

import (
	"sync"
	"testing"
)

func TestHostCheckConcurrentSetPort(t *testing.T) {
	s := &Server{}
	s.SetPort(8080)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 10_000 {
			s.SetPort(8080)
		}
	}()
	go func() {
		defer wg.Done()
		for range 10_000 {
			if !s.isAllowedHost("127.0.0.1:8080") || !s.isAllowedHost("localhost:8080") {
				t.Error("应允许与监听端口一致的环回 Host")
				return
			}
			if s.isAllowedHost("127.0.0.1:8081") || s.isAllowedHost("evil.example:8080") {
				t.Error("不得允许不同端口或非环回 Host")
				return
			}
		}
	}()
	wg.Wait()
}
