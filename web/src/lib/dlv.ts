// delve JSON-RPC 前端客户端
// 协议：后端桥接层做 framing 转换，前端直接发纯 JSON 给 WebSocket
// dlv API 参考 https://github.com/go-delve/delve/tree/master/Documentation/api
import { ref } from 'vue'

export interface Breakpoint { File: string; Line: number }
export interface StackFrame { PC: number; File: string; Line: number; Function: string }
export interface Variable { Name: string; Kind: string; Value: string; Type?: string; Address?: number }

export type DebugState = 'disconnected' | 'connecting' | 'listening' | 'connected' | 'paused' | 'running' | 'failed' | 'stopped'

export class DlvClient {
  private ws: WebSocket | null = null
  private id = 0
  private pending = new Map<number, { resolve: (v: any) => void; reject: (e: any) => void }>()

  state = ref<DebugState>('disconnected')
  currentFile = ref('')
  currentLine = ref(0)
  stack = ref<StackFrame[]>([])
  locals = ref<Variable[]>([])
  args = ref<Variable[]>([])
  goroutineID = ref(1)
  output = ref<string[]>([])

  // ---------- 事件回调 ----------
  onStopped?: (reason: string) => void
  onContinued?: () => void
  onOutput?: (text: string) => void

  async connect(projectId: number, token?: string): Promise<void> {
    this.disconnect()
    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    let url = `${proto}://${location.host}/api/v1/projects/${projectId}/debug/ws`
    if (token) url += `?token=${encodeURIComponent(token)}`
    this.state.value = 'connecting'
    return new Promise((resolve, reject) => {
      try {
        this.ws = new WebSocket(url)
      } catch (e) {
        this.state.value = 'failed'
        reject(e); return
      }
      const timeout = setTimeout(() => {
        this.ws?.close()
        this.state.value = 'failed'
        reject(new Error('连接 dlv 超时'))
      }, 10000)
      this.ws.onopen = () => {
        clearTimeout(timeout)
        this.state.value = 'listening'
        resolve()
      }
      this.ws.onerror = () => {
        clearTimeout(timeout)
        this.state.value = 'failed'
        this.rejectAllPending(new Error('WebSocket 连接失败'))
        reject(new Error('WebSocket 连接失败'))
      }
      this.ws.onclose = () => {
        this.rejectAllPending(new Error('调试连接已关闭'))
        // 连接失败时 onerror 已把状态置为 failed，这里不再覆盖
        if (this.state.value !== 'failed') {
          this.state.value = 'disconnected'
        }
      }
      this.ws.onmessage = (ev) => {
        this.handleMessage(typeof ev.data === 'string' ? ev.data : ev.data.toString())
      }
    })
  }

  disconnect() {
    if (this.ws) {
      this.ws.onclose = null
      this.ws.onerror = null
      this.ws.onmessage = null
      try { this.ws.close() } catch { /* ignore */ }
      this.ws = null
    }
    this.rejectAllPending(new Error('调试连接已断开'))
    this.state.value = 'disconnected'
  }

  /** 拒绝所有尚未收到响应的请求，避免界面在连接断开后卡住等待超时。 */
  private rejectAllPending(err: Error) {
    for (const [, p] of this.pending) {
      try { p.reject(err) } catch { /* promise 可能已 settle */ }
    }
    this.pending.clear()
  }

  private handleMessage(raw: string) {
    let msg: any
    try { msg = JSON.parse(raw) } catch { return }

    // 有 id 字段 → 请求的响应
    if ('id' in msg) {
      const pending = this.pending.get(msg.id)
      this.pending.delete(msg.id)
      if (pending) {
        if (msg.error) pending.reject(new Error(msg.error.message || JSON.stringify(msg.error)))
        else pending.resolve(msg.result)
      }
      return
    }

    // 没有 id → dlv 主动通知
    const method: string = msg.method || ''
    const params = msg.params || {}
    this.handleNotification(method, params)
  }

  private handleNotification(method: string, params: any) {
    switch (method) {
      case 'NotifyStopped':
        this.state.value = 'paused'
        // GoroutineID / ThreadID / State 等
        if (params.GoroutineID != null) this.goroutineID.value = params.GoroutineID
        // 从 State 里取 PC 对应的文件/行号
        if (params.State) {
          const st = params.State
          if (st.CurrentLoc) {
            this.currentFile.value = st.CurrentLoc.File || ''
            this.currentLine.value = st.CurrentLoc.Line || 0
          }
        }
        this.onStopped?.(params.Reason || 'pause')
        // 自动刷新 stack / locals
        this.refreshPauseState().catch(() => {})
        break
      case 'NotifyContinued':
      case 'NotifyExecuting':
        this.state.value = 'running'
        this.onContinued?.()
        break
      case 'NotifyTerminated':
      case 'NotifyExited':
        this.state.value = 'stopped'
        break
      case 'NotifyBreakingThread':
      case 'NotifyThreadGroupSelected':
        if (params.GID != null) this.goroutineID.value = params.GID
        break
      default:
        // 忽略其他通知
    }
  }

  private async sendRequest<T = any>(method: string, params: any = null): Promise<T> {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      throw new Error('WebSocket 未连接')
    }
    const id = ++this.id
    const body = JSON.stringify({ method, params, id })
    this.ws.send(body)
    return new Promise<T>((resolve, reject) => {
      const to = setTimeout(() => {
        this.pending.delete(id)
        reject(new Error(`${method} 请求超时`))
      }, 30000)
      this.pending.set(id, {
        resolve: (v: any) => { clearTimeout(to); resolve(v) },
        reject: (e: any) => { clearTimeout(to); reject(e) }
      })
    })
  }

  // ---------- 常用命令 ----------

  /** 设置断点（会覆盖之前的） */
  async setBreakpoints(bps: Breakpoint[]): Promise<any> {
    return this.sendRequest('SetBreakpoints', { Breakpoints: bps })
  }

  /** 继续执行（直到下一个断点） */
  async continue(): Promise<void> {
    this.state.value = 'running'
    return this.sendRequest('Continue')
  }

  /** 单步执行：进入函数 */
  async stepInto(): Promise<void> {
    this.state.value = 'running'
    return this.sendRequest('Step')
  }

  /** 单步执行：越过当前行（下一行） */
  async stepOver(): Promise<void> {
    this.state.value = 'running'
    return this.sendRequest('Next')
  }

  /** 单步执行：跳出当前函数 */
  async stepOut(): Promise<void> {
    this.state.value = 'running'
    return this.sendRequest('StepOut')
  }

  /** 暂停：中断执行停在当前位置 */
  async pause(): Promise<void> {
    return this.sendRequest('Halt')
  }

  /** 重启调试目标 */
  async restart(): Promise<void> {
    return this.sendRequest('Restart', { Reset: false })
  }

  /** 获取当前 goroutine 状态（判断 running/paused） */
  async getState(): Promise<any> {
    return this.sendRequest('State')
  }

  /** 获取调用栈 */
  async stacktrace(depth = 20): Promise<void> {
    const res: any = await this.sendRequest('Stacktrace', {
      GoroutineID: this.goroutineID.value,
      Depth: depth
    })
    const frames = (res?.Stacktrace || []).map((f: any) => ({
      PC: f.PC,
      File: f.Location?.File || '',
      Line: f.Location?.Line || 0,
      Function: f.Function?.Name || f.Function?.FullName || ''
    }))
    this.stack.value = frames
    if (frames.length > 0) {
      const top = frames[0]
      this.currentFile.value = top.File
      this.currentLine.value = top.Line
    }
  }

  /** 获取当前 goroutine 的局部变量 */
  async listLocalVars(frame = 0): Promise<void> {
    const res: any = await this.sendRequest('ListLocalVars', {
      GoroutineID: this.goroutineID.value,
      Frame: frame
    })
    this.locals.value = (res?.Locals || []).map((v: any) => ({
      Name: v.Name, Kind: v.Kind, Value: v.Value, Type: v.Type
    }))
  }

  /** 获取当前 goroutine 的函数参数 */
  async listFunctionArgs(frame = 0): Promise<void> {
    const res: any = await this.sendRequest('ListFunctionArgs', {
      GoroutineID: this.goroutineID.value,
      Frame: frame
    })
    this.args.value = (res?.Args || []).map((v: any) => ({
      Name: v.Name, Kind: v.Kind, Value: v.Value, Type: v.Type
    }))
  }

  /** 计算/查看一个表达式 */
  async eval(expr: string): Promise<string> {
    const res: any = await this.sendRequest('Eval', {
      Scope: { GoroutineID: this.goroutineID.value, Frame: 0 },
      Expr: expr
    })
    return res?.Result || ''
  }

  private async refreshPauseState() {
    try {
      await this.stacktrace()
      await Promise.all([
        this.listLocalVars(),
        this.listFunctionArgs()
      ])
    } catch {
      // ignore
    }
  }
}
