// Package debugger 的 WebSocket ↔ dlv TCP framing 桥。
//
// 双向透传 + 帧格式转换：
//
//	前端 ──WS(JSON)──▶ bridge ──TCP(Content-Length framing)──▶ dlv
//	dlv ──TCP(Content-Length framing)──▶ bridge ──WS(JSON)──▶ 前端
package debugger

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// Bridge 把一个 WS 连接接到 dlv 的 TCP 上，直到任一端断开。
// session 负责维护 dlv 端口等元数据。
func Bridge(w http.ResponseWriter, r *http.Request, sess *Session) error {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return err
	}
	defer ws.Close()

	// 先等 dlv 端口 ready（service.go Start 已经等过了，这里 double-check）
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", sess.DlvPort), 5*time.Second)
	if err != nil {
		return fmt.Errorf("连接 dlv 失败: %w", err)
	}
	defer conn.Close()

	sess.mu.Lock()
	sess.State = "connected"
	sess.mu.Unlock()

	// 订阅 dlv 的通知事件（有些事件是异步推送，不是请求响应）
	sub := sess.Subscribe()
	defer sess.Unsubscribe(sub)

	done := make(chan struct{}, 2)

	// goroutine 1：dlv TCP → WebSocket（读出 framing 头，剥离后把 body 原样发 WS）
	go func() {
		defer func() { done <- struct{}{} }()
		br := bufio.NewReader(conn)
		for {
			body, err := readFramed(br)
			if err != nil {
				return
			}
			if err := ws.WriteMessage(websocket.TextMessage, body); err != nil {
				return
			}
			// 同时广播通知事件给其他订阅者
			var envelope map[string]json.RawMessage
			if json.Unmarshal(body, &envelope) == nil {
				if _, hasID := envelope["id"]; !hasID {
					sess.Broadcast(body)
				}
			}
		}
	}()

	// goroutine 2：WebSocket → dlv TCP（WS 里是纯 JSON，加 framing 头发给 dlv）
	go func() {
		defer func() { done <- struct{}{} }()
		for {
			_, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			if err := writeFramed(conn, data); err != nil {
				return
			}
		}
	}()

	// 等任一方向断开
	<-done
	// 让另一个 goroutine 也退出
	_ = conn.Close()
	_ = ws.Close()
	return nil
}

// ---------- dlv framing ----------

// readFramed 从 Reader 读一条完整的 dlv 帧：
//
//	Content-Length: <n>\r\n
//	\r\n
//	<以 \r\n 结尾的 JSON>
func readFramed(r *bufio.Reader) ([]byte, error) {
	// 读 header 直到空行
	var contentLen int
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		// 兼容两种头：
		//   Content-Length: 42\r\n
		//   content-length: 42 (gopls)
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "content-length:") {
			val := strings.TrimSpace(low[len("content-length:"):])
			fmt.Sscanf(val, "%d", &contentLen)
		}
	}
	if contentLen == 0 {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		for len(line) > 0 && (line[len(line)-1] == '\n' || line[len(line)-1] == '\r') {
			line = line[:len(line)-1]
		}
		return line, nil
	}

	body := make([]byte, contentLen)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return body, nil
}

// writeFramed 给一段 JSON 数据加上 dlv 需要的 framing 头后写到 w。
func writeFramed(w io.Writer, body []byte) error {
	cleaned := body
	for len(cleaned) > 0 && (cleaned[len(cleaned)-1] == '\n' || cleaned[len(cleaned)-1] == '\r') {
		cleaned = cleaned[:len(cleaned)-1]
	}
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(cleaned))
	if _, err := w.Write([]byte(header)); err != nil {
		return err
	}
	if _, err := w.Write(cleaned); err != nil {
		return err
	}
	return nil
}

// ---------- 小工具 ----------

// 读 framing 的备用：dlv 某些版本回的是纯 \n 分隔 JSON，这里做一下兼容。
func readFramedLegacy(r *bufio.Reader) ([]byte, error) {
	return r.ReadBytes('\n')
}

// binary.BigEndian 的备用——dlv framing 不用这个，但给以后可能的 LSP 切换留着。
var _ = binary.BigEndian
