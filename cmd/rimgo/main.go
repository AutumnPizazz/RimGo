// RimGo：RimWorld 1.7 模组管理器，本地 WebUI。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"rimgo/internal/scan"
	"rimgo/internal/server"
	"rimgo/internal/store"
)

// version 由构建时通过 -ldflags "-X main.version=..." 注入。
var version = "0.1.0-dev"

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "监听地址；默认 127.0.0.1:0 由系统分配空闲端口")
	noBrowser := flag.Bool("no-browser", false, "启动后不自动打开浏览器")
	dataDir := flag.String("data-dir", "", "应用数据目录；默认 os.UserConfigDir()/rimgo")
	showVersion := flag.Bool("version", false, "打印版本号后退出")
	flag.Parse()

	if *showVersion {
		fmt.Printf("rimgo %s\n", version)
		return
	}

	if err := run(*addr, *noBrowser, *dataDir); err != nil {
		log.Fatalf("启动失败: %v", err)
	}
}

func run(addr string, noBrowser bool, dataDir string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("无效的 -addr %q: %w", addr, err)
	}
	// 服务只监听环回地址，不监听 0.0.0.0。
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return fmt.Errorf("-addr 只允许监听环回地址（127.0.0.1 或 localhost），收到 %q", host)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("监听 %s 失败: %w", addr, err)
	}
	defer ln.Close()
	actualPort := ln.Addr().(*net.TCPAddr).Port

	if dataDir == "" {
		dataDir = store.DefaultDataDir()
	}
	srv, err := server.New(server.Options{DataDir: dataDir, Port: actualPort, Env: scan.DefaultEnv()})
	if err != nil {
		return err
	}
	// 实际监听端口写入应用配置，下次启动不复用。
	if cfg, _, err := store.LoadConfig(store.AppPaths{DataDir: dataDir}.ConfigFile()); err == nil {
		cfg.LastPort = actualPort
		_ = store.SaveConfig(store.AppPaths{DataDir: dataDir}.ConfigFile(), cfg)
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/", actualPort)
	httpServer := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- httpServer.Serve(ln)
	}()

	srv.SetQuitFunc(func() {
		// 网页“退出程序”：先关闭服务，再退出进程。
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
		ln.Close()
		os.Exit(0)
	})

	fmt.Printf("RimGo %s 已启动: %s\n", version, url)
	fmt.Println("按 Ctrl+C 退出。")
	if !noBrowser {
		if err := openBrowser(url); err != nil {
			fmt.Printf("无法自动打开浏览器（%v），请手动访问上面的地址。\n", err)
		}
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sigCh:
		fmt.Println("\n正在退出...")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
		return nil
	case err := <-serveErr:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	}
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return fmt.Errorf("不支持的平台 %s", runtime.GOOS)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
