package main

import (
	"fmt"
	"os"

	"imahub/internal/mcpserver"
)

// handleMCP 启动 MCP stdio server：imahub mcp serve
func handleMCP(args []string) {
	if len(args) == 0 || args[0] != "serve" {
		fmt.Println("用法: imahub mcp serve")
		fmt.Println("启动标准 MCP（Model Context Protocol）stdio 服务，把 imahub 能力暴露为可被 AI 助手发现/调用的工具与资源。")
		fmt.Println("客户端配置示例（stdio）：command=imahub, args=[mcp, serve]")
		return
	}
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	mcpserver.SetVersion(version)
	if err := mcpserver.Serve(exe, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "MCP 服务退出:", err)
		os.Exit(1)
	}
}
