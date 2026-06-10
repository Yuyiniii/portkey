// Package sshx 封装 golang.org/x/crypto/ssh，提供连接、流式执行命令、
// 硬件信息采集和交互式终端能力。命名为 sshx 以避免与标准库混淆。
package sshx

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"portkey/internal/store"

	"golang.org/x/crypto/ssh"
)

// Client 是对单台服务器的一次 SSH 连接。
type Client struct {
	conn   *ssh.Client
	server store.Server
}

// Dial 按 server 配置建立 SSH 连接。
// auth=password 用账号密码认证；否则（key / 空）用私钥认证。
func Dial(server store.Server) (*Client, error) {
	var auths []ssh.AuthMethod
	if server.Auth == "password" {
		if server.Password == "" {
			return nil, fmt.Errorf("未提供密码")
		}
		auths = append(auths, ssh.Password(server.Password))
	} else {
		key, err := os.ReadFile(server.Key)
		if err != nil {
			return nil, fmt.Errorf("读取私钥失败: %w", err)
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return nil, fmt.Errorf("解析私钥失败: %w", err)
		}
		auths = append(auths, ssh.PublicKeys(signer))
	}
	port := server.Port
	if port == 0 {
		port = 22
	}
	cfg := &ssh.ClientConfig{
		User:            server.User,
		Auth:            auths,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 个人部署场景，不校验 host key
		Timeout:         10 * time.Second,
	}
	addr := net.JoinHostPort(server.Host, strconv.Itoa(port))
	conn, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		return nil, fmt.Errorf("SSH 连接失败: %w", err)
	}
	return &Client{conn: conn, server: server}, nil
}

// Close 关闭连接。
func (c *Client) Close() error { return c.conn.Close() }

// wrap 在命令前自动 source env_source，解决非交互式 SSH 的 PATH 问题。
func (c *Client) wrap(command string) string {
	if c.server.EnvSource != "" {
		return fmt.Sprintf("source %s 2>/dev/null; %s", c.server.EnvSource, command)
	}
	return command
}

// Run 在 cwd 下执行 command，逐行回调输出（stdout+stderr 合并）。
// ctx 取消或超时会强制关闭会话。返回命令退出错误。
func (c *Client) Run(ctx context.Context, cwd, command string, onLine func(string)) error {
	session, err := c.conn.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	pr, pw := io.Pipe()
	session.Stdout = pw
	session.Stderr = pw

	full := c.wrap(command)
	if cwd != "" {
		full = fmt.Sprintf("cd %s && %s", cwd, full)
	}

	done := make(chan struct{})
	go func() {
		scanner := bufio.NewScanner(pr)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			onLine(scanner.Text())
		}
		close(done)
	}()

	if err := session.Start(full); err != nil {
		pw.Close()
		return err
	}

	// 在 goroutine 中等待命令结束，以便 ctx 取消时能抢占。
	runErr := make(chan error, 1)
	go func() { runErr <- session.Wait() }()

	select {
	case <-ctx.Done():
		session.Signal(ssh.SIGKILL)
		session.Close()
		pw.Close()
		<-done
		return ctx.Err()
	case err := <-runErr:
		pw.Close()
		<-done
		return err
	}
}

// Shell 是一个带 PTY 的交互式 shell 会话，支持写入输入与调整窗口尺寸。
type Shell struct {
	session *ssh.Session
	stdin   io.WriteCloser
}

// OpenShell 启动带 PTY 的交互式 shell，输出写入 out（通常是 WebSocket）。
// 返回的 Shell 可写入用户输入、调整尺寸；调用方负责 Wait/Close。
func (c *Client) OpenShell(cols, rows int, out io.Writer) (*Shell, error) {
	session, err := c.conn.NewSession()
	if err != nil {
		return nil, err
	}
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		session.Close()
		return nil, err
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		session.Close()
		return nil, err
	}
	session.Stdout = out
	session.Stderr = out
	if err := session.Shell(); err != nil {
		session.Close()
		return nil, err
	}
	return &Shell{session: session, stdin: stdin}, nil
}

// Write 把用户输入字节写入 shell。
func (s *Shell) Write(p []byte) (int, error) { return s.stdin.Write(p) }

// Resize 调整 PTY 窗口尺寸（列、行）。
func (s *Shell) Resize(cols, rows int) error { return s.session.WindowChange(rows, cols) }

// Wait 阻塞直到 shell 退出。
func (s *Shell) Wait() error { return s.session.Wait() }

// Close 关闭 shell 会话。
func (s *Shell) Close() error { return s.session.Close() }

// Exec 执行单条命令并返回合并输出（用于连接测试 / 硬件采集 / Web 终端单命令）。
func (c *Client) Exec(command string) (string, error) {
	session, err := c.conn.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	out, err := session.CombinedOutput(c.wrap(command))
	return string(out), err
}
