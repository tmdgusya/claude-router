package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const defaultAddr = "http://127.0.0.1:8080"

func main() {
	// 인자가 없으면 라우터 실행 + Claude Code 실행
	if len(os.Args) < 2 {
		launch()
		return
	}

	addr := os.Getenv("CR_ADDR")
	if addr == "" {
		addr = defaultAddr
	}

	switch os.Args[1] {
	case "set":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "usage: cr set <task-type>")
			os.Exit(1)
		}
		setTaskType(addr, os.Args[2])
	case "status":
		getStatus(addr)
	case "list":
		getStatus(addr) // status includes task info
	case "reload":
		doPost(addr, "/api/reload")
	case "stats":
		if len(os.Args) >= 3 && os.Args[2] == "reset" {
			doPost(addr, "/api/stats/reset")
		} else {
			getJSON(addr, "/api/stats")
		}
	default:
		printUsage()
		os.Exit(1)
	}
}

// launch는 라우터를 시작하고 Claude Code를 실행합니다
func launch() {
	addr := os.Getenv("CR_ADDR")
	if addr == "" {
		addr = defaultAddr
	}

	// 1. 라우터가 이미 실행 중인지 확인
	if !isRouterRunning(addr) {
		fmt.Println("Starting claude-router...")
		
		// 라우터 바이너리 경로 찾기
		routerPath := findRouterBinary()
		if routerPath == "" {
			fatal(fmt.Errorf("claude-router binary not found. Please run 'make build' first"))
		}

		// 라우터 백그라운드에서 실행
		cmd := exec.Command(routerPath)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			fatal(fmt.Errorf("failed to start claude-router: %w", err))
		}

		// 라우터가 준비될 때까지 대기 (최대 10초)
		if !waitForRouter(addr, 10*time.Second) {
			cmd.Process.Kill()
			fatal(fmt.Errorf("claude-router failed to start within 10 seconds"))
		}
		fmt.Println("claude-router is ready")
		
		// Claude 종료 시 라우터도 종료되도록 설정
		defer func() {
			fmt.Println("\nShutting down claude-router...")
			cmd.Process.Signal(os.Interrupt)
			cmd.Wait()
		}()
	} else {
		fmt.Println("claude-router is already running")
	}

	// 2. Claude Code 실행 (환경변수 설정)
	fmt.Println("Starting Claude Code...")
	claudeCmd := exec.Command("claude")
	claudeCmd.Env = append(os.Environ(), "ANTHROPIC_BASE_URL="+addr)
	claudeCmd.Stdin = os.Stdin
	claudeCmd.Stdout = os.Stdout
	claudeCmd.Stderr = os.Stderr

	if err := claudeCmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		fatal(err)
	}
}

// isRouterRunning은 라우터가 실행 중인지 확인합니다
func isRouterRunning(addr string) bool {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Get(addr + "/api/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

// waitForRouter는 라우터가 준비될 때까지 대기합니다
func waitForRouter(addr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if isRouterRunning(addr) {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

// findRouterBinary은 claude-router 바이너리 경로를 찾습니다
func findRouterBinary() string {
	// 1. 현재 실행 파일과 같은 디렉토리 확인
	execPath, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(execPath)
		candidate := filepath.Join(dir, "claude-router")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}

	// 2. PATH에서 확인
	if path, err := exec.LookPath("claude-router"); err == nil {
		return path
	}

	// 3. 상대 경로 (개발 환경)
	candidates := []string{
		"./bin/claude-router",
		"../claude-router",
		"./claude-router",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}

	return ""
}

func setTaskType(addr, taskType string) {
	body, _ := json.Marshal(map[string]string{"task_type": taskType})
	resp, err := http.NewRequest("PUT", addr+"/api/task-type", bytes.NewReader(body))
	if err != nil {
		fatal(err)
	}
	resp.Header.Set("Content-Type", "application/json")
	client := &http.Client{}
	r, err := client.Do(resp)
	if err != nil {
		fatal(err)
	}
	defer r.Body.Close()
	printResponse(r)
}

func getStatus(addr string) {
	getJSON(addr, "/api/status")
}

func getJSON(addr, path string) {
	resp, err := http.Get(addr + path)
	if err != nil {
		fatal(err)
	}
	defer resp.Body.Close()
	printResponse(resp)
}

func doPost(addr, path string) {
	resp, err := http.Post(addr+path, "application/json", nil)
	if err != nil {
		fatal(err)
	}
	defer resp.Body.Close()
	printResponse(resp)
}

func printResponse(resp *http.Response) {
	data, _ := io.ReadAll(resp.Body)
	var pretty bytes.Buffer
	if json.Indent(&pretty, data, "", "  ") == nil {
		fmt.Println(pretty.String())
	} else {
		fmt.Println(string(data))
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

func printUsage() {
	fmt.Println(strings.TrimSpace(`
cr - claude-router CLI

Usage:
  cr                   Launch claude-router and start Claude Code
  cr set <task-type>   Switch current task type
  cr status            Show current status and stats
  cr list              List task types
  cr reload            Force config reload
  cr stats             Show token usage stats
  cr stats reset       Reset token counters

Environment:
  CR_ADDR              Router address (default: http://127.0.0.1:8080)
`))
}
