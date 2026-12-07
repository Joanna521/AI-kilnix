<template>
  <div class="h-full flex flex-col">
    <!-- Top bar -->
    <header class="flex items-center gap-4 px-6 py-3 border-b border-slate-800 bg-slate-950/80 backdrop-blur shrink-0">
      <router-link to="/" class="text-slate-500 hover:text-slate-300">
        <ArrowLeft class="w-5 h-5" />
      </router-link>
      <div class="w-8 h-8 rounded-lg bg-indigo-500/15 border border-indigo-500/30 flex items-center justify-center">
        <Globe class="w-4 h-4 text-indigo-400" />
      </div>
      <div class="flex-1 min-w-0">
        <div class="flex items-center gap-2">
          <h1 class="font-semibold truncate">{{ store.current?.name }}</h1>
          <span class="px-2 py-0.5 rounded text-xs font-medium" :class="statusCls(store.current?.status || '')">{{ statusLabel(store.current?.status || '') }}</span>
          <span class="px-2 py-0.5 rounded text-xs bg-slate-800 text-slate-400">{{ appTypeLabel }}</span>
        </div>
        <div class="text-xs text-slate-500 font-mono truncate">{{ store.current?.git_path }}</div>
      </div>
      <span class="text-xs text-slate-500 font-mono">{{ branch }}</span>
      <span class="text-xs text-slate-500">PRD {{ store.current?.current_prd_version }}</span>

      <!-- 演进历史 -->
      <button
        class="p-2 rounded-lg border transition"
        :class="showHistory ? 'bg-indigo-500/15 border-indigo-500/40 text-indigo-300' : 'bg-slate-900 border-slate-700 text-slate-400 hover:text-slate-200 hover:border-slate-600'"
        title="演进历史"
        @click="showHistory = !showHistory"
      >
        <Clock class="w-4 h-4" />
      </button>

      <!-- Git 操作 -->
      <div class="relative">
        <button @click="showGitMenu = !showGitMenu" class="btn-secondary flex items-center gap-1.5 py-1.5 px-3">
          <GitBranch class="w-4 h-4" /> Git
          <ChevronDown class="w-3 h-3" />
        </button>
        <div v-if="showGitMenu" class="absolute right-0 mt-2 w-64 bg-slate-900 border border-slate-700 rounded-lg shadow-xl z-20 overflow-hidden" @click.stop>
          <button @click="openSyncGit()" class="w-full text-left px-4 py-2.5 text-sm hover:bg-slate-800 flex items-center gap-2">
            <GitBranch class="w-4 h-4 text-indigo-400" /> 同步到 Git
          </button>
          <div class="border-t border-slate-800"></div>
          <button @click="openAddRemote()" class="w-full text-left px-4 py-2.5 text-sm hover:bg-slate-800 flex items-center gap-2">
            <Plus class="w-4 h-4 text-indigo-400" /> 添加 Remote
          </button>
          <div class="border-t border-slate-800"></div>
          <div class="px-4 py-2 text-xs text-slate-500 font-medium">当前 Remotes</div>
          <div v-if="remotes.length === 0" class="px-4 py-3 text-xs text-slate-600">还没有 remote</div>
          <div v-for="r in remotes" :key="r.name" class="px-4 py-2 text-xs font-mono border-t border-slate-800/50">
            <div class="text-slate-300 flex items-center justify-between">
              <span class="font-semibold">{{ r.name }}</span>
              <button @click="openPush(r.name)" class="text-indigo-400 hover:text-indigo-300 text-xs flex items-center gap-1">
                <Upload class="w-3 h-3" /> Push
              </button>
            </div>
            <div class="text-slate-600 truncate">{{ r.urls[0] }}</div>
          </div>
          <button v-if="remotes.length > 0" @click="openPush(remotes[0].name)" class="w-full text-left px-4 py-2.5 text-sm hover:bg-slate-800 flex items-center gap-2 border-t border-slate-800 text-indigo-400">
            <Upload class="w-4 h-4" /> Push 到 {{ remotes[0].name }}
          </button>
        </div>
      </div>
    </header>

    <!-- 添加 Remote 对话框 -->
    <div v-if="showAddRemote" class="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" @click.self="showAddRemote = false">
      <div class="bg-slate-900 border border-slate-700 rounded-xl w-full max-w-sm p-6">
        <h3 class="text-base font-semibold mb-4 flex items-center gap-2"><Plus class="w-4 h-4 text-indigo-400" /> 添加 Remote</h3>
        <div class="space-y-3">
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">名称</label>
            <input v-model="remoteForm.name" class="input" placeholder="origin" />
          </div>
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">URL</label>
            <input v-model="remoteForm.url" class="input" placeholder="https://gitee.com/user/repo.git" />
          </div>
        </div>
        <div v-if="remoteErr" class="mt-3 p-2 rounded bg-red-500/10 border border-red-500/30 text-red-300 text-xs">{{ remoteErr }}</div>
        <div class="flex justify-end gap-2 mt-5">
          <button @click="showAddRemote = false" class="btn-secondary">取消</button>
          <button @click="doAddRemote" class="btn-primary" :disabled="!remoteForm.name || !remoteForm.url">确定</button>
        </div>
      </div>
    </div>

    <!-- Push 对话框 -->
    <div v-if="showPush" class="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" @click.self="showPush = false">
      <div class="bg-slate-900 border border-slate-700 rounded-xl w-full max-w-sm p-6">
        <h3 class="text-base font-semibold mb-4 flex items-center gap-2"><Upload class="w-4 h-4 text-indigo-400" /> Push 到 {{ pushRemote }}</h3>
        <p class="text-xs text-slate-500 mb-4">推送到 <span class="font-mono text-slate-300">{{ currentRemoteURL }}</span></p>
        <div v-if="pushEnvCred" class="mb-3 p-3 rounded-lg bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs flex items-center gap-2">
          <ShieldCheck class="w-4 h-4 shrink-0" />
          已检测到环境变量凭据，用户名 / Token 可留空
        </div>
        <div class="space-y-3">
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">用户名</label>
            <input v-model="pushForm.username" class="input" :placeholder="pushEnvCred ? '使用环境变量凭据' : 'Gitee 用户名'" />
          </div>
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">Access Token</label>
            <input v-model="pushForm.token" type="password" class="input" :placeholder="pushEnvCred ? '使用环境变量凭据' : 'Private 仓库需要 PAT'" />
          </div>
        </div>
        <div v-if="pushMsg" class="mt-3 p-2 rounded text-xs" :class="pushMsgOk ? 'bg-emerald-500/10 border border-emerald-500/30 text-emerald-300' : 'bg-red-500/10 border border-red-500/30 text-red-300'">{{ pushMsg }}</div>
        <div class="flex justify-end gap-2 mt-5">
          <button @click="showPush = false" class="btn-secondary" :disabled="pushing">取消</button>
          <button @click="doPush" class="btn-primary" :disabled="pushing">
            {{ pushing ? 'Pushing...' : '推送' }}
          </button>
        </div>
      </div>
    </div>

    <!-- 同步到 Git 对话框 -->
    <div v-if="showSyncGit" class="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" @click.self="closeSyncGit">
      <div class="bg-slate-900 border border-slate-700 rounded-xl w-full max-w-lg p-6 shadow-2xl">
        <div class="flex items-center justify-between mb-4">
          <h3 class="text-lg font-semibold flex items-center gap-2">
            <GitBranch class="w-5 h-5 text-indigo-400" /> 同步到 Git
          </h3>
          <button class="text-slate-500 hover:text-slate-200" @click="closeSyncGit">
            <X class="w-5 h-5" />
          </button>
        </div>

        <div class="mb-4 p-3 rounded-lg bg-slate-950/60 border border-slate-800">
          <p class="text-sm text-slate-200 font-medium">{{ store.current?.name }}</p>
          <p class="text-[11px] text-slate-500 font-mono mt-1 break-all">{{ store.current?.git_path }}</p>
        </div>

        <div v-if="syncAccountsLoaded && !hasAnyGitCredential" class="mb-4 p-3 rounded-lg bg-amber-500/10 border border-amber-500/30 text-amber-300 text-xs">
          服务器环境变量中未检测到 Git 凭据。请先配置 GITHUB_TOKEN / GITEE_TOKEN / GITLAB_TOKEN / GITCODE_TOKEN 或 GIT_TOKEN。
        </div>

        <div class="space-y-4">
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">新建远端仓库到</label>
            <select v-model="syncForm.platform" class="input">
              <option
                v-for="opt in gitPlatformOptions"
                :key="opt.value"
                :value="opt.value"
                :disabled="!opt.hasToken"
              >{{ opt.label }}{{ opt.hasToken ? '' : '（未配置凭据）' }}</option>
            </select>
            <p class="text-[11px] text-slate-600 mt-1">使用环境变量中的账号与凭据自动创建同名仓库。</p>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="text-xs font-medium text-slate-400 mb-1 block">组织 / 用户名（可空）</label>
              <input v-model="syncForm.owner" class="input" placeholder="默认当前账号" />
            </div>
            <label class="flex items-end gap-2 pb-2 text-xs text-slate-400 cursor-pointer">
              <input v-model="syncForm.private" type="checkbox" class="accent-indigo-500" />
              私有仓库
            </label>
          </div>

          <div class="flex items-center gap-2 text-[11px] text-slate-600">
            <span class="flex-1 border-t border-slate-800"></span>
            或绑定已有仓库
            <span class="flex-1 border-t border-slate-800"></span>
          </div>

          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">已有仓库地址（可空）</label>
            <input v-model="syncForm.remote_url" class="input font-mono" placeholder="https://gitee.com/user/repo.git" />
          </div>
        </div>

        <div v-if="syncErr" class="mt-4 p-2.5 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-xs">{{ syncErr }}</div>

        <div class="flex justify-end gap-2 mt-6">
          <button class="btn-secondary" :disabled="syncing" @click="closeSyncGit">取消</button>
          <button class="btn-primary" :disabled="syncing" @click="doSyncGit">
            {{ syncing ? '同步中...' : '开始同步' }}
          </button>
        </div>
      </div>
    </div>

    <!-- 同步结果提示 -->
    <div v-if="syncToast" class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-lg bg-emerald-500/15 border border-emerald-500/40 text-emerald-300 text-sm shadow-xl max-w-md">
      {{ syncToast }}
    </div>

    <!-- Main 2 columns -->
    <div class="flex-1 flex min-h-0">
      <!-- Middle: IDE 工作区 + 预览 -->
      <section class="flex-1 flex flex-col min-w-0 min-h-0">
        <div class="flex items-center gap-1 px-4 py-2 border-b border-slate-800 shrink-0">
          <button
            v-for="t in tabs" :key="t.key" type="button"
            class="px-3 py-1.5 text-sm rounded-md transition"
            :class="activeTab === t.key ? 'bg-slate-800 text-slate-100' : 'text-slate-500 hover:text-slate-300'"
            @click="activeTab = t.key"
          >{{ t.label }}</button>
        </div>

        <!-- IDE 工作区：文件树 + 文件编辑区 -->
        <div v-if="activeTab === 'files'" class="flex-1 flex min-h-0">
          <!-- 文件结构树 -->
          <aside class="w-60 border-r border-slate-800 flex flex-col min-h-0 shrink-0 bg-slate-950/40">
            <div class="px-3 py-2 border-b border-slate-800 flex items-center justify-between shrink-0">
              <span class="text-[11px] font-semibold tracking-wide text-slate-500 flex items-center gap-1.5">
                <FolderTree class="w-3.5 h-3.5" /> 资源管理器
              </span>
              <button class="text-slate-500 hover:text-slate-300 p-1 rounded hover:bg-slate-800" title="刷新文件树" @click="loadFiles()">
                <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': treeLoading }" />
              </button>
            </div>
            <div class="flex-1 overflow-auto py-1 text-[13px] select-none">
              <button
                v-for="row in treeRows" :key="row.path" type="button"
                class="w-full flex items-center gap-1.5 pr-2 py-[3px] text-left hover:bg-slate-800/60 transition-colors"
                :class="!row.isDir && activeFilePath === row.path ? 'bg-indigo-500/15 text-indigo-200' : 'text-slate-400'"
                :style="{ paddingLeft: `${row.depth * 12 + 8}px` }"
                :title="row.path"
                @click="row.isDir ? toggleDir(row.path) : openFile(row.path)"
              >
                <ChevronRight v-if="row.isDir" class="w-3.5 h-3.5 shrink-0 transition-transform" :class="row.expanded ? 'rotate-90' : ''" />
                <span v-else class="w-3.5 shrink-0"></span>
                <FolderOpen v-if="row.isDir && row.expanded" class="w-4 h-4 shrink-0 text-amber-400/80" />
                <Folder v-else-if="row.isDir" class="w-4 h-4 shrink-0 text-amber-400/80" />
                <FileCode2 v-else class="w-4 h-4 shrink-0 text-slate-500" />
                <span class="truncate">{{ row.name }}</span>
              </button>
              <div v-if="!treeLoading && treeRows.length === 0" class="px-4 py-8 text-xs text-slate-600 text-center">暂无文件</div>
            </div>
          </aside>

          <!-- 文件编辑区 -->
          <div class="flex-1 flex flex-col min-w-0 min-h-0">
            <!-- 已打开文件标签 -->
            <div class="flex items-stretch border-b border-slate-800 shrink-0 overflow-x-auto bg-slate-950/30">
              <button
                v-for="f in openedFiles" :key="f.path" type="button"
                class="group flex items-center gap-2 px-3 py-2 text-xs border-r border-slate-800 whitespace-nowrap transition-colors"
                :class="f.path === activeFilePath ? 'bg-slate-900 text-slate-200' : 'text-slate-500 hover:text-slate-300 hover:bg-slate-900/50'"
                @click="activateFile(f.path)"
              >
                <FileCode2 class="w-3.5 h-3.5 shrink-0" />
                <span>{{ f.name }}</span>
                <span v-if="isDirty(f)" class="w-2 h-2 rounded-full bg-amber-400 shrink-0"></span>
                <span class="w-4 h-4 rounded flex items-center justify-center hover:bg-slate-700" title="关闭" @click.stop="closeFile(f.path)">
                  <X class="w-3 h-3" />
                </span>
              </button>
              <div v-if="openedFiles.length === 0" class="px-3 py-2 text-xs text-slate-600">未打开文件</div>
            </div>

            <!-- 路径与保存 -->
            <div class="flex items-center gap-2 px-3 py-1.5 border-b border-slate-800 shrink-0">
              <span class="text-[11px] font-mono text-slate-500 truncate">{{ activeFilePath || '—' }}</span>
              <div v-if="currentFile" class="ml-auto flex items-center gap-2 shrink-0">
                <span v-if="saveMsg" class="text-[11px] text-emerald-400">{{ saveMsg }}</span>
                <span v-if="fileErr" class="text-[11px] text-red-400 max-w-[280px] truncate">{{ fileErr }}</span>
                <div v-if="currentIsMarkdown" class="flex items-center rounded-md border border-slate-700 overflow-hidden">
                  <button
                    type="button"
                    class="px-2 py-1 text-[11px] transition"
                    :class="!currentPreview ? 'bg-slate-700 text-slate-100' : 'text-slate-400 hover:text-slate-200'"
                    @click="setPreview(false)"
                  >编辑</button>
                  <button
                    type="button"
                    class="px-2 py-1 text-[11px] transition"
                    :class="currentPreview ? 'bg-slate-700 text-slate-100' : 'text-slate-400 hover:text-slate-200'"
                    @click="setPreview(true)"
                  >预览</button>
                </div>
                <button class="btn-secondary py-1 px-2.5 text-xs flex items-center gap-1.5" :disabled="!isDirty(currentFile) || saving" @click="saveCurrentFile">
                  <Save class="w-3.5 h-3.5" /> {{ saving ? '保存中...' : '保存' }}
                </button>
              </div>
            </div>

            <!-- 调试控制条：Go 项目可用 -->
            <div
              v-if="canDebug"
              class="px-3 py-1.5 border-b border-slate-800 flex items-center gap-1.5 flex-wrap bg-slate-950/60"
            >
              <template v-if="debugState === 'disconnected' || debugState === 'failed'">
                <button
                  class="inline-flex items-center gap-1.5 px-3 py-1 rounded-md text-xs font-medium bg-emerald-600 hover:bg-emerald-500 text-white disabled:opacity-50"
                  :disabled="debugStarting || !currentFile"
                  @click="startDebugging"
                  title="以调试模式启动 Go 服务，运行到断点处暂停"
                >
                  <Play class="w-3 h-3" /> {{ debugStarting ? '启动中...' : '🐞 调试启动' }}
                </button>
              </template>
              <template v-else>
                <span class="px-2 py-0.5 rounded text-[11px] font-medium"
                  :class="{
                    'bg-emerald-500/15 text-emerald-400 border border-emerald-500/30': debugState === 'running',
                    'bg-amber-500/15 text-amber-400 border border-amber-500/30': debugState === 'paused',
                    'bg-slate-500/15 text-slate-400 border border-slate-500/30': debugState !== 'running' && debugState !== 'paused'
                  }"
                >{{ debugState === 'running' ? '▶ 运行中' : debugState === 'paused' ? '⏸ 已暂停' : debugState }}</span>
                <template v-if="debugState === 'paused'">
                  <button class="dbg-btn" @click="debugContinue" title="继续运行 (F5)">
                    <Play class="w-3 h-3" /> 继续
                  </button>
                  <button class="dbg-btn" @click="debugNext" title="越过当前行 (F10)">
                    <ChevronRight class="w-3 h-3" /> 单步
                  </button>
                  <button class="dbg-btn" @click="debugStepInto" title="进入函数 (F11)">
                    <Terminal class="w-3 h-3" /> 步入
                  </button>
                  <button class="dbg-btn" @click="debugStepOut" title="跳出函数">
                    <ArrowLeft class="w-3 h-3" /> 步出
                  </button>
                </template>
                <template v-else-if="debugState === 'running'">
                  <button class="dbg-btn" @click="debugPause" title="暂停 (Ctrl+F5)">⏸ 暂停</button>
                </template>
                <button class="dbg-btn-danger" @click="stopDebugging" title="停止调试">
                  <Square class="w-3 h-3" /> 停止
                </button>
                <span v-if="debugState === 'paused'" class="ml-2 text-[11px] text-amber-400 font-mono">
                  {{ pausedFile?.split('/').pop() || pausedFile }}:{{ pausedLine }}
                </span>
              </template>
              <span v-if="debugErr" class="ml-auto text-[11px] text-red-400 truncate max-w-[50%]">{{ debugErr }}</span>
            </div>

            <!-- Monaco 编辑器 -->
            <div class="flex-1 min-h-0 relative">
              <div v-if="!currentFile" class="absolute inset-0 flex flex-col items-center justify-center text-center px-6">
                <FileText class="w-10 h-10 text-slate-700 mb-3" />
                <p class="text-sm text-slate-400">从左侧文件树打开一个文件</p>
                <p class="text-xs text-slate-600 mt-1">默认会打开项目的启动文件</p>
              </div>
              <template v-else>
                <div ref="editorEl" class="absolute inset-0" v-show="!currentPreview"></div>
                <div
                  v-if="currentPreview"
                  class="absolute inset-0 overflow-auto md-preview"
                  v-html="previewHtml"
                ></div>
              </template>
              <div v-if="fileLoading" class="absolute inset-0 bg-slate-950/60 flex items-center justify-center">
                <Loader2 class="w-6 h-6 text-indigo-400 animate-spin" />
              </div>
            </div>
          </div>
        </div>

        <!-- 运行 / 测试 / 预览 -->
        <div v-else-if="activeTab === 'run'" class="flex-1 flex flex-col min-h-0 bg-slate-950">
          <div class="flex items-center gap-2 px-4 py-2.5 border-b border-slate-800 shrink-0 flex-wrap">
            <span class="text-xs font-semibold text-slate-300">预览状态</span>
            <span class="px-2 py-0.5 rounded text-xs font-medium" :class="runStateCls">{{ runStateLabel }}</span>
            <button class="btn-secondary py-1 px-3 text-xs flex items-center gap-1.5" :disabled="runLoading || runState === 'running' || runState === 'starting'" @click="startRun">
              <Play class="w-3.5 h-3.5" /> 重新启动
            </button>
            <button class="btn-secondary py-1 px-3 text-xs flex items-center gap-1.5" :disabled="runState === 'stopped'" @click="stopRun">
              <Square class="w-3.5 h-3.5" /> 停止
            </button>
            <button class="btn-secondary py-1 px-3 text-xs flex items-center gap-1.5" :disabled="testing" @click="runTests">
              <FlaskConical class="w-3.5 h-3.5" /> {{ testing ? '测试中...' : '测试' }}
            </button>
            <div v-if="entries.length > 1" class="flex items-center gap-1.5">
              <span class="text-[11px] text-slate-500">启动目标</span>
              <select v-model="selectedEntry" class="input py-1 text-xs" style="width: 190px" @change="restartWithEntry">
                <option v-for="e in entries" :key="e.dir" :value="e.dir">{{ e.has_http ? '🌐 ' : '⌨ ' }}{{ e.dir === '.' ? '根目录' : e.dir }}</option>
              </select>
            </div>
            <div class="flex items-center gap-1.5">
              <span class="text-[11px] text-slate-500">功能页面</span>
              <select v-model="selectedPage" class="input py-1 text-xs" style="width: 180px">
                <option v-for="pg in pages" :key="pg.path" :value="pg.path">{{ pg.label }}（{{ pg.path }}）</option>
              </select>
            </div>
            <div class="ml-auto flex items-center gap-2 min-w-0">
              <a v-for="u in runUrls" :key="u" :href="u" target="_blank" rel="noreferrer" class="text-[11px] font-mono text-indigo-400 hover:text-indigo-300 truncate">{{ u }}</a>
              <button v-if="previewSrc" class="btn-secondary py-1 px-2 text-xs flex items-center gap-1 shrink-0" @click="openPreview">
                <ExternalLink class="w-3.5 h-3.5" /> 打开页面
              </button>
            </div>
          </div>

          <!-- 应用预览 -->
          <div class="flex-1 min-h-0 relative bg-slate-900">
            <template v-if="previewSrc && (runState === 'running' || runState === 'failed')">
              <button class="btn-secondary py-1 px-2 text-[11px] absolute top-2 right-2 z-10" @click="previewKey++">刷新预览</button>
              <iframe :key="previewKey + '|' + previewSrc" :src="previewSrc" class="w-full h-full border-0 bg-white"></iframe>
            </template>
            <div v-else class="absolute inset-0 flex flex-col items-center justify-center text-center px-6">
              <div class="w-12 h-12 rounded-xl bg-gradient-to-br from-emerald-500/20 to-indigo-500/20 flex items-center justify-center mb-3">
                <Play class="w-6 h-6 text-emerald-400" />
              </div>
              <p class="text-sm text-slate-300">{{ runState === 'starting' ? '正在自动启动应用...' : runState === 'failed' ? '启动失败，请查看下方日志' : '应用尚未运行' }}</p>
              <p class="text-xs text-slate-500 mt-1">打开预览会自动启动应用并加载首页，可在上方切换启动目标与功能页面。</p>
            </div>
          </div>

          <!-- 测试输出 -->
          <div v-if="testOutput" class="shrink-0 border-t border-slate-800 bg-slate-950">
            <div class="px-3 py-1.5 flex items-center justify-between border-b border-slate-800">
              <span class="text-[11px] text-slate-400 flex items-center gap-1.5"><FlaskConical class="w-3.5 h-3.5" /> 测试输出</span>
              <div class="flex items-center gap-2">
                <span class="text-[11px]" :class="testOK ? 'text-emerald-400' : 'text-red-400'">{{ testOK ? '通过' : '失败' }}</span>
                <button class="text-slate-500 hover:text-slate-300" @click="testOutput = ''"><X class="w-3.5 h-3.5" /></button>
              </div>
            </div>
            <pre class="max-h-44 overflow-auto p-3 text-[11px] font-mono text-slate-300 whitespace-pre-wrap">{{ testOutput }}</pre>
          </div>

          <!-- 运行日志 -->
          <div class="h-56 shrink-0 border-t border-slate-800 flex flex-col">
            <div class="px-3 py-1.5 flex items-center justify-between border-b border-slate-800 shrink-0">
              <span class="text-[11px] text-slate-400 flex items-center gap-1.5"><Terminal class="w-3.5 h-3.5" /> 运行日志</span>
              <button class="text-slate-500 hover:text-slate-300 p-1 rounded hover:bg-slate-800" title="刷新" @click="refreshRun">
                <RefreshCw class="w-3.5 h-3.5" />
              </button>
            </div>
            <div ref="logEl" class="flex-1 overflow-auto p-3 font-mono text-[11px] leading-relaxed">
              <div v-for="(l, i) in runLogs" :key="i" class="whitespace-pre-wrap" :class="logLineCls(l)">{{ l }}</div>
              <div v-if="runLogs.length === 0" class="text-slate-600">暂无日志</div>
            </div>
          </div>
        </div>

        <!-- 打包 / 下载 -->
        <div v-else-if="activeTab === 'package'" class="flex-1 flex flex-col min-h-0 bg-slate-950">
          <div class="flex items-center gap-2 px-4 py-2.5 border-b border-slate-800 shrink-0 flex-wrap">
            <span class="text-xs font-semibold text-slate-300">打包状态</span>
            <span class="px-2 py-0.5 rounded text-xs font-medium" :class="pkgStateCls">{{ pkgStateLabel }}</span>
            <button class="btn-primary py-1 px-3 text-xs flex items-center gap-1.5" :disabled="pkgLoading || pkgState === 'building'" @click="startPackage">
              <Package class="w-3.5 h-3.5" /> {{ pkgState === 'building' ? '打包中...' : '开始打包' }}
            </button>
            <a v-if="pkgDownloadUrl" :href="pkgDownloadUrl" class="btn-primary py-1 px-3 text-xs flex items-center gap-1.5">
              <Download class="w-3.5 h-3.5" /> 下载安装包
            </a>
            <span v-if="pkgArtifact" class="text-[11px] text-slate-500 font-mono truncate">{{ pkgArtifact }}<span v-if="pkgSize"> · {{ formatSize(pkgSize) }}</span></span>
            <button class="ml-auto text-slate-500 hover:text-slate-300 p-1 rounded hover:bg-slate-800" title="刷新" @click="refreshPackage">
              <RefreshCw class="w-3.5 h-3.5" />
            </button>
          </div>

          <div class="px-4 py-3 border-b border-slate-800 shrink-0 text-xs text-slate-500 leading-relaxed">
            <p>Web 项目会构建前端与后端并生成一键启动包：解压后 Windows 双击 <span class="text-slate-300 font-mono">run.bat</span>，浏览器打开 <span class="text-slate-300 font-mono">http://localhost:3000</span> 即可使用。</p>
            <p class="mt-1">微信小程序 / Android 打包源码（Android 含 gradlew 时构建 APK），Windows 桌面应用构建 exe。</p>
          </div>

          <div class="flex-1 min-h-0 flex flex-col">
            <div class="px-3 py-1.5 border-b border-slate-800 flex items-center gap-1.5 text-[11px] text-slate-400 shrink-0">
              <Terminal class="w-3.5 h-3.5" /> 打包日志
            </div>
            <div ref="pkgLogEl" class="flex-1 overflow-auto p-3 font-mono text-[11px] leading-relaxed">
              <div v-for="(l, i) in pkgLogs" :key="i" class="whitespace-pre-wrap" :class="logLineCls(l)">{{ l }}</div>
              <div v-if="pkgLogs.length === 0" class="text-slate-600">暂无打包日志</div>
            </div>
          </div>
        </div>

        <!-- 系统详细设计图 -->
        <div v-else-if="activeTab === 'design'" class="flex-1 overflow-auto p-6">
          <div class="max-w-4xl mx-auto">
            <div class="flex items-start justify-between gap-4 mb-5">
              <div class="min-w-0">
                <h3 class="text-base font-semibold text-slate-200 flex items-center gap-2">
                  <Network class="w-4 h-4 text-indigo-400" /> 系统详细设计
                </h3>
                <p class="text-xs text-slate-500 mt-1">{{ design?.overview || '基于当前技术栈与需求，生成系统架构图、功能模块图、数据模型图与核心流程时序图。' }}</p>
                <p v-if="design" class="text-[11px] text-slate-600 mt-1">生成时间 {{ design.generated_at }} · 模型 {{ design.model }}</p>
              </div>
              <button class="btn-primary shrink-0" :disabled="designLoading" @click="generateDesign">
                <Loader2 v-if="designLoading" class="w-4 h-4 animate-spin" />
                <Sparkles v-else class="w-4 h-4" />
                {{ designLoading ? '生成中...' : design ? '重新生成' : '生成设计图' }}
              </button>
            </div>

            <div v-if="designErr" class="mb-4 p-3 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-sm">{{ designErr }}</div>

            <div v-if="designLoading" class="card p-12 text-center">
              <Loader2 class="w-8 h-8 mx-auto mb-3 text-indigo-400 animate-spin" />
              <p class="text-sm text-slate-300">AI 正在生成系统详细设计图</p>
              <p class="text-xs text-slate-500 mt-1">通常需要 30-90 秒，请稍候...</p>
            </div>
            <div v-else-if="!design" class="card p-12 text-center">
              <Network class="w-10 h-10 mx-auto mb-3 text-slate-700" />
              <p class="text-sm text-slate-400 mb-1">还没有系统设计图</p>
              <p class="text-xs text-slate-500">根据当前技术栈与核心功能，自动生成架构、模块、数据模型与流程设计图。</p>
            </div>
            <div v-else class="space-y-4">
              <div v-for="(d, i) in design.diagrams" :key="d.title + i" class="card p-5">
                <div class="flex items-center justify-between gap-3 mb-1">
                  <h4 class="text-sm font-semibold text-slate-200">{{ d.title }}</h4>
                  <span class="text-[10px] px-2 py-0.5 rounded bg-slate-800 text-slate-400 shrink-0">{{ diagramTypeLabel(d.type) }}</span>
                </div>
                <p v-if="d.description" class="text-xs text-slate-500 mb-3">{{ d.description }}</p>
                <div :id="`design-diagram-${i}`" class="overflow-x-auto bg-slate-950/60 border border-slate-800 rounded-lg p-3 [&_svg]:max-w-full [&_svg]:h-auto"></div>
              </div>
            </div>
          </div>
        </div>

        <!-- Code diff -->
        <div v-else-if="activeTab === 'diff'" class="flex-1 overflow-auto">
          <div v-if="diffLoading" class="p-10 text-center text-slate-500">加载 diff...</div>
          <pre v-else-if="diffContent" class="text-xs font-mono leading-relaxed p-4 overflow-auto">{{ diffContent }}</pre>
          <div v-else class="p-10 text-center text-slate-500">
            <FileQuestion class="w-10 h-10 mx-auto mb-3 text-slate-700" />
            <p class="text-sm">点击右上角时钟图标打开演进历史，选择记录查看对应的 Git Diff</p>
          </div>
        </div>

        <!-- Git log -->
        <div v-else-if="activeTab === 'git'" class="flex-1 overflow-auto p-4">
          <div v-if="store.evolutions.length === 0" class="text-center py-10 text-slate-500 text-sm">暂无记录</div>
          <div v-for="e in store.evolutions" :key="'git-' + e.id" class="flex items-center gap-3 py-2 border-b border-slate-800">
            <GitCommit class="w-4 h-4 text-slate-600 shrink-0" />
            <span class="font-mono text-xs text-indigo-400 shrink-0">{{ shortHash(e.commit_hash) }}</span>
            <span class="text-sm text-slate-300 truncate">{{ e.trigger_text }}</span>
            <span class="text-xs text-slate-600 ml-auto shrink-0">{{ e.created_at.slice(0, 16) }}</span>
          </div>
        </div>

        <!-- Tech stack -->
        <div v-else-if="activeTab === 'stack'" class="flex-1 overflow-auto p-6">
          <div class="max-w-2xl mx-auto space-y-6">
            <div v-if="!currentStack" class="text-sm text-slate-500">
              当前技术栈：<span class="font-mono">{{ store.current?.tech_stack }}</span>（暂无明细）
            </div>
            <template v-else>
              <div>
                <h3 class="text-base font-semibold text-slate-200">后端 · {{ currentStack.name }}</h3>
                <p class="text-xs text-slate-500 mt-1">{{ currentStack.summary }}</p>
              </div>
              <div class="space-y-2">
                <div v-for="g in groupedComponents" :key="g.category" class="flex gap-3">
                  <span class="w-20 shrink-0 text-xs text-slate-500">{{ g.label }}</span>
                  <div class="flex flex-wrap gap-1.5">
                    <span
                      v-for="c in g.items" :key="c.name + c.version"
                      class="px-2 py-0.5 rounded bg-slate-800 text-slate-300 text-xs"
                      :title="c.note || ''"
                    >
                      {{ c.name }}<span class="text-slate-500 ml-1">{{ c.version }}</span>
                    </span>
                  </div>
                </div>
              </div>
            </template>

            <template v-if="store.current?.app_type === 'web' && currentFrontend">
              <div class="pt-4 border-t border-slate-800">
                <h3 class="text-base font-semibold text-slate-200">前端 · {{ currentFrontend.name }} {{ currentFrontend.version }}</h3>
                <p class="text-xs text-slate-500 mt-1">{{ currentFrontend.summary }}<span v-if="currentUIName"> · UI：{{ currentUIName }}</span></p>
              </div>
              <div class="space-y-2">
                <div v-for="g in groupedFrontendComponents" :key="g.category" class="flex gap-3">
                  <span class="w-20 shrink-0 text-xs text-slate-500">{{ g.label }}</span>
                  <div class="flex flex-wrap gap-1.5">
                    <span
                      v-for="c in g.items" :key="c.name + c.version"
                      class="px-2 py-0.5 rounded bg-slate-800 text-slate-300 text-xs"
                      :title="c.note || ''"
                    >
                      {{ c.name }}<span class="text-slate-500 ml-1">{{ c.version }}</span>
                    </span>
                  </div>
                </div>
              </div>
            </template>

            <template v-if="customTechItems.length > 0">
              <div class="pt-4 border-t border-slate-800">
                <h3 class="text-base font-semibold text-slate-200">自定义技术选型</h3>
                <p class="text-xs text-slate-500 mt-1">创建项目时手动覆盖的技术名与版本</p>
              </div>
              <div class="space-y-2">
                <div v-for="g in groupedCustomTech" :key="'custom-' + g.category" class="flex gap-3">
                  <span class="w-20 shrink-0 text-xs text-slate-500">{{ g.label }}</span>
                  <div class="flex flex-wrap gap-1.5">
                    <span
                      v-for="c in g.items" :key="c.name + c.version"
                      class="px-2 py-0.5 rounded bg-indigo-500/15 text-indigo-300 text-xs"
                      :title="c.note || ''"
                    >
                      {{ c.name }}<span class="text-indigo-400/70 ml-1">{{ c.version }}</span>
                    </span>
                  </div>
                </div>
              </div>
            </template>
          </div>
        </div>
      </section>

      <!-- Right: Chat / Evolve -->
      <aside class="w-80 border-l border-slate-800 flex flex-col shrink-0 min-h-0">
        <div class="px-4 py-3 border-b border-slate-800 flex items-center gap-2">
          <MessageSquare class="w-4 h-4 text-fuchsia-400" />
          <h2 class="text-sm font-semibold text-slate-300">AI 演进</h2>
        </div>

        <!-- Messages -->
        <div class="flex-1 overflow-y-auto p-4 space-y-3">
          <div v-if="messages.length === 0" class="text-center py-8">
            <div class="w-12 h-12 mx-auto rounded-xl bg-gradient-to-br from-indigo-500/20 to-fuchsia-500/20 flex items-center justify-center mb-3">
              <Bot class="w-6 h-6 text-indigo-400" />
            </div>
            <p class="text-xs text-slate-500">告诉 Kilnix 你想怎么演进这个项目</p>
          </div>

          <div v-for="(m, i) in messages" :key="i" class="flex gap-2" :class="m.role === 'user' ? 'justify-end' : ''">
            <div
              class="max-w-[85%] px-3 py-2 rounded-lg text-sm whitespace-pre-wrap"
              :class="m.role === 'user'
                ? 'bg-indigo-500/20 text-indigo-100 border border-indigo-500/30'
                : 'bg-slate-800/80 text-slate-300 border border-slate-700'"
            >{{ m.content }}</div>
          </div>

          <div v-if="evolving" class="flex gap-2">
            <div class="px-3 py-2 rounded-lg text-sm bg-slate-800/80 border border-slate-700 flex items-center gap-2">
              <Loader2 class="w-3.5 h-3.5 animate-spin text-indigo-400" />
              <span class="text-slate-400">{{ elapsedText }}</span>
            </div>
          </div>
        </div>

        <!-- Input -->
        <div class="p-3 border-t border-slate-800 space-y-2">
          <select v-model="triggerType" class="input">
            <option value="maintain">🔧 维护（修改现有功能）</option>
            <option value="create">✨ 新增（全新功能）</option>
            <option value="fix">🐛 修复（报错/异常）</option>
            <option value="refactor">♻️ 重构（优化结构）</option>
          </select>
          <div class="flex gap-2">
            <textarea
              v-model="instruction"
              class="input min-h-[80px] resize-none flex-1"
              placeholder="例如：给博客加一个标签分类页面"
              @keydown.enter.exact.prevent="send"
            ></textarea>
            <button class="btn-primary self-end" :disabled="!instruction.trim() || evolving" @click="send">
              <Send class="w-4 h-4" />
            </button>
          </div>
          <div class="flex flex-wrap gap-1.5">
            <button
              v-for="q in quickPrompts" :key="q" type="button"
              class="text-[11px] px-2 py-1 rounded bg-slate-800 hover:bg-slate-700 text-slate-400 hover:text-slate-200 transition"
              @click="instruction = q"
            >{{ q }}</button>
          </div>
        </div>
      </aside>
    </div>

    <!-- 演进历史抽屉（右侧，默认隐藏） -->
    <transition
      enter-active-class="transition-opacity duration-200"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition-opacity duration-150"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div v-if="showHistory" class="fixed inset-0 bg-black/50 z-30" @click="showHistory = false"></div>
    </transition>
    <transition
      enter-active-class="transition-transform duration-200 ease-out"
      enter-from-class="translate-x-full"
      enter-to-class="translate-x-0"
      leave-active-class="transition-transform duration-150 ease-in"
      leave-from-class="translate-x-0"
      leave-to-class="translate-x-full"
    >
      <aside v-if="showHistory" class="fixed top-0 right-0 h-full w-80 bg-slate-950 border-l border-slate-800 z-40 flex flex-col shadow-2xl">
        <div class="px-4 py-3 border-b border-slate-800 flex items-center justify-between shrink-0">
          <h2 class="text-sm font-semibold text-slate-300 flex items-center gap-2">
            <History class="w-4 h-4 text-indigo-400" /> 演进历史
          </h2>
          <div class="flex items-center gap-1">
            <button class="text-slate-500 hover:text-slate-300 p-1 rounded hover:bg-slate-800" title="刷新" @click="store.refreshCurrent()">
              <RefreshCw class="w-3.5 h-3.5" />
            </button>
            <button class="text-slate-500 hover:text-slate-300 p-1 rounded hover:bg-slate-800" title="关闭" @click="showHistory = false">
              <X class="w-4 h-4" />
            </button>
          </div>
        </div>
        <div class="flex-1 overflow-y-auto p-3 space-y-2">
          <div
            v-for="e in store.evolutions" :key="e.id"
            class="p-3 rounded-lg border border-slate-800 hover:border-slate-700 cursor-pointer transition-all"
            :class="{ 'border-indigo-500/50 bg-indigo-500/5': selectedEvo?.id === e.id }"
            @click="selectedEvo = e"
          >
            <div class="flex items-center justify-between mb-1.5">
              <span :class="tagCls(e.trigger_type)">{{ triggerLabel(e.trigger_type) }}</span>
              <span class="text-[10px] text-slate-600">{{ timeAgo(e.created_at) }}</span>
            </div>
            <p class="text-xs text-slate-400 line-clamp-2 mb-2">{{ e.trigger_text }}</p>
            <div class="flex items-center gap-2 text-[10px] text-slate-600 font-mono">
              <span>{{ shortHash(e.commit_hash) }}</span>
              <span v-if="e.build_status === 'success'" class="text-emerald-500">✓</span>
              <span v-else-if="e.build_status === 'failed'" class="text-red-500">✗</span>
            </div>
          </div>
          <div v-if="store.evolutions.length === 0" class="text-center py-10 text-sm text-slate-600">
            还没有演进记录
          </div>
        </div>
      </aside>
    </transition>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, onBeforeUnmount, computed, ref, reactive, watch, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import {
  ArrowLeft, Globe, History, RefreshCw, GitCommit, FileQuestion,
  MessageSquare, Bot, Send, Loader2, GitBranch, ChevronDown, Plus, Upload, X, ShieldCheck,
  Network, Sparkles, Clock, FolderTree, Folder, FolderOpen, FileCode2, FileText,
  ChevronRight, Save, Play, Square, FlaskConical, ExternalLink, Terminal,
  Package, Download
} from 'lucide-vue-next'
import mermaid from 'mermaid'
import monaco, { languageOf, ensureCompletionProviders, updateDepFile, clearDepFile } from '@/lib/monaco'
import { DlvClient, type Variable, type StackFrame } from '@/lib/dlv'
import { renderMarkdown } from '@/utils/markdown'
import { useAppStore } from '@/stores/app'
import { api, type Evolution, type CredentialStatus, type TechComponent, type DesignResult, type CustomTechItem, type GitAccounts } from '@/api'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const store = useAppStore()
const authStore = useAuthStore()
const projectId = computed(() => Number(route.params.id))

mermaid.initialize({ startOnLoad: false, theme: 'dark', securityLevel: 'loose' })

const APP_TYPE_LABELS: Record<string, string> = {
  web: 'Web 网站', wechat: '微信小程序', android: '安卓应用', windows: 'Windows 桌面'
}
const appTypeLabel = computed(() => APP_TYPE_LABELS[store.current?.app_type || 'web'] || 'Web 网站')

// ---------- Git (Remote + Push) ----------
const showGitMenu = ref(false)
const showAddRemote = ref(false)
const showPush = ref(false)
const remotes = ref<{ name: string; urls: string[] }[]>([])
const branch = ref('main')
const remoteForm = ref({ name: 'origin', url: '' })
const remoteErr = ref('')
const pushRemote = ref('')
const pushForm = ref({ username: '', token: '' })
const pushMsg = ref('')
const pushMsgOk = ref(true)
const pushing = ref(false)
const credStatus = ref<CredentialStatus | null>(null)

const currentRemoteURL = computed(() => {
  const r = remotes.value.find(x => x.name === pushRemote.value)
  return r?.urls?.[0] || ''
})

// 当前 remote 平台是否已配置环境变量凭据
const pushEnvCred = computed(() => {
  const s = credStatus.value
  if (!s) return false
  const u = currentRemoteURL.value.toLowerCase()
  let p = ''
  if (u.includes('gitee.com')) p = 'gitee'
  else if (u.includes('github.com')) p = 'github'
  else if (u.includes('gitcode.com')) p = 'gitcode'
  else if (u.includes('gitlab')) p = 'gitlab'
  if (p) return !!(s as any)[p]
  return s.generic
})

async function loadGit() {
  try {
    remotes.value = (await api.listRemotes(projectId.value)) || []
  } catch {}
  try {
    const b = await api.currentBranch(projectId.value)
    branch.value = b.branch
  } catch {}
}

function openAddRemote() { showGitMenu.value = false; remoteErr.value = ''; remoteForm.value = { name: 'origin', url: '' }; showAddRemote.value = true }

async function doAddRemote() {
  remoteErr.value = ''
  try {
    await api.addRemote(projectId.value, remoteForm.value.name, remoteForm.value.url)
    showAddRemote.value = false
    await loadGit()
  } catch (e: any) {
    remoteErr.value = e.message
  }
}

function openPush(name: string) {
  showGitMenu.value = false
  pushMsg.value = ''
  pushForm.value = { username: '', token: '' }
  pushRemote.value = name
  showPush.value = true
  if (!credStatus.value) {
    api.credentialStatus()
      .then(s => { credStatus.value = s })
      .catch(() => {})
  }
}

async function doPush() {
  pushMsg.value = ''
  pushing.value = true
  try {
    const r = await api.push(projectId.value, pushRemote.value, pushForm.value.username, pushForm.value.token)
    pushMsg.value = `✅ 推送成功! commit: ${(r.commit || '').slice(0, 8)}`
    pushMsgOk.value = true
    await store.refreshCurrent()
  } catch (e: any) {
    pushMsg.value = '❌ ' + e.message
    pushMsgOk.value = false
  } finally {
    pushing.value = false
  }
}

// ---------- 同步到 Git ----------
const GIT_PLATFORM_LABELS: Record<string, string> = {
  gitee: 'Gitee', github: 'GitHub', gitlab: 'GitLab', gitcode: 'GitCode'
}
const showSyncGit = ref(false)
const syncing = ref(false)
const syncErr = ref('')
const syncToast = ref('')
const syncAccountsLoaded = ref(false)
const syncAccounts = ref<GitAccounts | null>(null)
const syncForm = reactive({
  platform: 'gitee',
  owner: '',
  private: true,
  remote_url: ''
})

const gitPlatformOptions = computed(() =>
  (syncAccounts.value?.accounts || []).map(a => ({
    value: a.platform,
    label: GIT_PLATFORM_LABELS[a.platform] || a.platform,
    hasToken: a.has_token
  }))
)

const hasAnyGitCredential = computed(() =>
  (syncAccounts.value?.accounts || []).some(a => a.has_token)
)

async function openSyncGit() {
  showGitMenu.value = false
  syncErr.value = ''
  syncForm.platform = 'gitee'
  syncForm.owner = ''
  syncForm.private = true
  syncForm.remote_url = ''
  showSyncGit.value = true
  try {
    syncAccounts.value = await api.gitAccounts()
    const first = gitPlatformOptions.value.find(o => o.hasToken)
    if (first) syncForm.platform = first.value
  } catch {
  } finally {
    syncAccountsLoaded.value = true
  }
}

function closeSyncGit() {
  if (syncing.value) return
  showSyncGit.value = false
}

async function doSyncGit() {
  if (syncing.value) return
  syncErr.value = ''

  const remoteURL = syncForm.remote_url.trim()
  if (!remoteURL) {
    const opt = gitPlatformOptions.value.find(o => o.value === syncForm.platform)
    if (!opt || !opt.hasToken) {
      syncErr.value = `未配置 ${GIT_PLATFORM_LABELS[syncForm.platform] || syncForm.platform} 凭据，请先设置对应环境变量，或填写已有仓库地址`
      return
    }
  }

  syncing.value = true
  try {
    const res = await api.syncGit(projectId.value, {
      platform: syncForm.platform,
      owner: syncForm.owner.trim() || undefined,
      private: syncForm.private,
      remote_url: remoteURL || undefined
    })
    showSyncGit.value = false
    syncToast.value = res.created
      ? `已创建远端仓库并推送：${res.remote_url}`
      : `已绑定远端仓库并推送：${res.remote_url}`
    window.setTimeout(() => { syncToast.value = '' }, 5000)
    await loadGit()
    await store.refreshCurrent()
  } catch (e: any) {
    syncErr.value = e?.message || '同步失败'
  } finally {
    syncing.value = false
  }
}


onMounted(async () => {
  store.loadStacks().catch(() => {})
  await store.openProject(projectId.value)
  if (store.evolutions.length > 0) selectedEvo.value = store.evolutions[0]
  await loadGit()
  await loadDepFiles()
  if (activeTab.value === 'files') await loadFiles()
})

watch(() => route.params.id, async () => {
  design.value = null
  designErr.value = ''
  resetWorkspace()
  resetRunState()
  resetPkgState()
  await store.openProject(projectId.value)
  selectedEvo.value = store.evolutions[0] || null
  await loadGit()
  await loadDepFiles()
  if (activeTab.value === 'design') await loadDesign()
  if (activeTab.value === 'files') await loadFiles()
  if (activeTab.value === 'run') await enterPreview()
  if (activeTab.value === 'package') startPkgTimer()
})

// ---------- Tabs ----------
const tabs = [
  { key: 'files', label: '📁 文件' },
  { key: 'run', label: '🖥 预览' },
  { key: 'package', label: '📦 打包' },
  { key: 'design', label: '🧭 设计图' },
  { key: 'diff', label: '🔀 Diff' },
  { key: 'git', label: '📜 Git Log' },
  { key: 'stack', label: '技术栈' }
]
const activeTab = ref('files')

// ---------- IDE 工作区（文件树 + 文件编辑区） ----------
interface OpenedFile {
  path: string
  name: string
  content: string
  original: string
  language: string
  /** Markdown 文件是否处于预览模式 */
  preview: boolean
}

/** 是否为可预览的 Markdown 文件 */
function isMarkdownPath(path: string): boolean {
  return /\.(md|markdown|mdx)$/i.test(path)
}
interface TreeRow {
  name: string
  path: string
  depth: number
  isDir: boolean
  expanded?: boolean
}

const allFiles = ref<string[]>([])
const entryFile = ref('')
const expandedDirs = ref<Set<string>>(new Set<string>())
const treeLoading = ref(false)
const fileLoading = ref(false)
const openedFiles = ref<OpenedFile[]>([])
const activeFilePath = ref('')
const saving = ref(false)
const saveMsg = ref('')
const fileErr = ref('')
const editorEl = ref<HTMLElement | null>(null)
type MonacoEditor = ReturnType<typeof monaco.editor.create>
let editor: MonacoEditor | null = null
let suppressChange = false

// ---------- 调试器（dlv）相关 ----------
const dlv = new DlvClient()
const debugState = computed(() => dlv.state.value)
const debugStarting = ref(false)
const debugErr = ref('')
const breakpoints = new Map<string, Set<number>>() // path → line numbers
// Monaco 的 decoration 是按 model（文件）存储的，切换文件时必须按路径分别记录 id，
// 否则旧文件的 id 无法在新 model 上移除，回到旧文件时会叠加重复的断点标记。
const bpDecorations = new Map<string, string[]>() // path → decoration ids
const pauseDecorations = new Map<string, string[]>() // path → decoration ids
const pausedFile = ref('')
const pausedLine = ref(0)
const debugStack = ref<StackFrame[]>([])
const debugLocals = ref<Variable[]>([])
const debugArgs = ref<Variable[]>([])
const goProject = ref(false) // loadDepFiles 探测到 go.mod 后置 true

/** 当前项目是否是 Go 项目（能调试）：以实际探测到 go.mod 为准 */
const canDebug = computed(() => goProject.value)

const currentFile = computed(() => openedFiles.value.find(f => f.path === activeFilePath.value) || null)
const isDirty = (f: OpenedFile) => f.content !== f.original

/** 当前文件是否为 Markdown */
const currentIsMarkdown = computed(() => !!currentFile.value && isMarkdownPath(currentFile.value.path))
/** 当前是否处于 Markdown 预览模式 */
const currentPreview = computed(() => !!currentFile.value && currentFile.value.preview)
/** Markdown 预览 HTML */
const previewHtml = computed(() => renderMarkdown(currentFile.value?.content || ''))

function setPreview(on: boolean) {
  const f = currentFile.value
  if (!f || !isMarkdownPath(f.path)) return
  f.preview = on
  if (!on) nextTick(() => syncEditor())
}

const treeRows = computed<TreeRow[]>(() => {
  type Node = { name: string; path: string; isDir: boolean; children?: Node[] }
  const roots: Node[] = []
  const dirMap = new Map<string, Node>()
  for (const file of allFiles.value) {
    const parts = file.split('/')
    let container = roots
    let parent = ''
    for (let i = 0; i < parts.length - 1; i++) {
      const dirPath = parent ? `${parent}/${parts[i]}` : parts[i]
      let node = dirMap.get(dirPath)
      if (!node) {
        node = { name: parts[i], path: dirPath, isDir: true, children: [] }
        dirMap.set(dirPath, node)
        container.push(node)
      }
      container = node.children!
      parent = dirPath
    }
    container.push({ name: parts[parts.length - 1], path: file, isDir: false })
  }
  const sortNodes = (nodes: Node[]) => {
    nodes.sort((a, b) => (a.isDir === b.isDir ? a.name.localeCompare(b.name) : a.isDir ? -1 : 1))
    nodes.forEach(n => n.children && sortNodes(n.children))
  }
  sortNodes(roots)
  const rows: TreeRow[] = []
  const walk = (nodes: Node[], depth: number) => {
    for (const n of nodes) {
      if (n.isDir) {
        const expanded = expandedDirs.value.has(n.path)
        rows.push({ name: n.name, path: n.path, depth, isDir: true, expanded })
        if (expanded && n.children) walk(n.children, depth + 1)
      } else {
        rows.push({ name: n.name, path: n.path, depth, isDir: false })
      }
    }
  }
  walk(roots, 0)
  return rows
})

async function loadFiles() {
  treeLoading.value = true
  fileErr.value = ''
  try {
    const r = await api.listFiles(projectId.value)
    allFiles.value = r.files || []
    entryFile.value = r.entry || ''
    // 默认展开启动文件所在的目录
    const dirs = new Set<string>()
    if (entryFile.value) {
      const parts = entryFile.value.split('/')
      let cur = ''
      for (let i = 0; i < parts.length - 1; i++) {
        cur = cur ? `${cur}/${parts[i]}` : parts[i]
        dirs.add(cur)
      }
    }
    expandedDirs.value = dirs
    if (!currentFile.value && entryFile.value) await openFile(entryFile.value)
  } catch (e: any) {
    fileErr.value = e.message
  } finally {
    treeLoading.value = false
  }
}

function resetWorkspace() {
  openedFiles.value = []
  activeFilePath.value = ''
  allFiles.value = []
  entryFile.value = ''
  expandedDirs.value = new Set<string>()
  fileErr.value = ''
  saveMsg.value = ''
  disposeEditor()
}

function toggleDir(path: string) {
  const set = new Set(expandedDirs.value)
  if (set.has(path)) set.delete(path)
  else set.add(path)
  expandedDirs.value = set
}

async function openFile(path: string) {
  const exist = openedFiles.value.find(f => f.path === path)
  if (exist) {
    activateFile(path)
    return
  }
  fileLoading.value = true
  fileErr.value = ''
  try {
    const r = await api.readFile(projectId.value, path)
    const name = r.path.split('/').pop() || r.path
    openedFiles.value.push({
      path: r.path,
      name,
      content: r.content,
      original: r.content,
      language: languageOf(r.path),
      // Markdown 默认直接进入预览，方便阅读；可一键切回编辑
      preview: isMarkdownPath(r.path)
    })
    activeFilePath.value = r.path
    await nextTick()
    mountEditor()
    syncEditor()
  } catch (e: any) {
    fileErr.value = e.message
  } finally {
    fileLoading.value = false
  }
}

function activateFile(path: string) {
  if (path === activeFilePath.value) return
  activeFilePath.value = path
  nextTick(() => syncEditor())
}

function closeFile(path: string) {
  const idx = openedFiles.value.findIndex(f => f.path === path)
  if (idx < 0) return
  const f = openedFiles.value[idx]
  if (isDirty(f) && !window.confirm(`「${f.name}」有未保存的修改，确定关闭吗？`)) return
  openedFiles.value.splice(idx, 1)
  if (activeFilePath.value === path) {
    const next = openedFiles.value[idx] || openedFiles.value[idx - 1] || null
    activeFilePath.value = next?.path || ''
    nextTick(() => (next ? syncEditor() : disposeEditor()))
  }
}

// 预读项目依赖文件，填充 Monaco 语言服务的包名补全缓存，
// 同时探测 go.mod 是否存在（决定调试器是否可用）。
async function loadDepFiles() {
  clearDepFile()
  goProject.value = false
  // go.mod 可能在根目录或 backend/server/api 子目录，逐个探测
  const goModPaths = ['go.mod', 'backend/go.mod', 'server/go.mod', 'api/go.mod']
  const otherCandidates: { key: 'packageJson' | 'requirementsTxt' | 'pomXml'; path: string }[] = [
    { key: 'packageJson', path: 'package.json' },
    { key: 'requirementsTxt', path: 'requirements.txt' },
    { key: 'pomXml', path: 'pom.xml' }
  ]
  const readOne = async (path: string): Promise<string | null> => {
    try {
      const r = await api.readFile(projectId.value, path)
      return r.content || null
    } catch {
      return null
    }
  }
  // go.mod：命中第一个即标记为 Go 项目并写入缓存
  for (const p of goModPaths) {
    const content = await readOne(p)
    if (content) {
      goProject.value = true
      updateDepFile({ goMod: content })
      break
    }
  }
  await Promise.all(otherCandidates.map(async c => {
    const content = await readOne(c.path)
    if (content) updateDepFile({ [c.key]: content })
  }))
}

function mountEditor() {
  if (editor || !editorEl.value) return
  ensureCompletionProviders()
  editor = monaco.editor.create(editorEl.value, {
    value: '',
    theme: 'kilnix-dark',
    automaticLayout: true,
    fontSize: 13,
    lineHeight: 20,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
    minimap: { enabled: false },
    scrollBeyondLastLine: false,
    smoothScrolling: true,
    tabSize: 2,
    renderLineHighlight: 'line',
    scrollbar: { verticalScrollbarSize: 10, horizontalScrollbarSize: 10 }
  })
  editor.onDidChangeModelContent(() => {
    if (suppressChange) return
    const f = currentFile.value
    if (f) f.content = editor!.getValue()
  })
  // Ctrl/Cmd + S 保存
  editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => { saveCurrentFile() })
  // gutter 点击 → 断点切换
  editor.onMouseDown((e) => {
    if (e.target.type !== monaco.editor.MouseTargetType.GUTTER_LINE_NUMBERS &&
        e.target.type !== monaco.editor.MouseTargetType.GUTTER_LINE_DECORATIONS) return
    const line = e.target.position?.lineNumber
    const f = currentFile.value
    if (!line || !f) return
    toggleBreakpoint(f.path, line)
  })
  // 当暂停行变化时更新 decorations
  dlv.onStopped = (reason) => {
    const f = currentFile.value
    if (f && dlv.currentFile.value === f.path) {
      // 滚动到暂停行
      editor?.revealLineInCenterIfOutsideViewport(dlv.currentLine.value)
    }
    pausedFile.value = dlv.currentFile.value
    pausedLine.value = dlv.currentLine.value
    debugStack.value = dlv.stack.value
    debugLocals.value = dlv.locals.value
    debugArgs.value = dlv.args.value
    refreshPauseDecorations()
  }
  dlv.onContinued = () => {
    pausedFile.value = ''
    pausedLine.value = 0
    clearPauseDecorations()
  }
}

function syncEditor() {
  const f = currentFile.value
  if (!f) return
  if (!editor) mountEditor()
  if (!editor) return
  const model = editor.getModel()
  suppressChange = true
  if (model) {
    monaco.editor.setModelLanguage(model, f.language)
    if (model.getValue() !== f.content) model.setValue(f.content)
  } else {
    editor.setValue(f.content)
  }
  suppressChange = false
  editor.focus()
  refreshCurrentFileDecorations()
}

function disposeEditor() {
  editor?.dispose()
  editor = null
  bpDecorations.clear()
  pauseDecorations.clear()
}

// ---------- 调试函数 ----------

function toggleBreakpoint(path: string, line: number) {
  let lines = breakpoints.get(path)
  if (!lines) {
    lines = new Set()
    breakpoints.set(path, lines)
  }
  if (lines.has(line)) lines.delete(line)
  else lines.add(line)
  refreshBpDecorations(path)
  // 如果 dlv 已连接，同步给它
  if (dlv.state.value !== 'disconnected') {
    const all: { File: string; Line: number }[] = []
    for (const [fp, ls] of breakpoints) {
      for (const ln of ls) all.push({ File: absoluteFilePath(fp), Line: ln })
    }
    dlv.setBreakpoints(all).catch(() => {})
  }
}

/** 前端路径 → dlv 能识别的文件绝对路径（统一正斜杠，避免 Windows 反斜杠导致断点不命中） */
function absoluteFilePath(rel: string): string {
  const gp = ((store.current as any)?.git_path || '').replace(/\\/g, '/')
  const clean = rel.replace(/\\/g, '/').replace(/^\/+/, '')
  return gp ? `${gp}/${clean}` : clean
}

function refreshBpDecorations(path: string) {
  if (!editor) return
  const f = currentFile.value
  if (!f || f.path !== path) return
  const lines = breakpoints.get(path) || new Set<number>()
  const newDecos = Array.from(lines).sort((a, b) => a - b).map(line => ({
    range: new monaco.Range(line, 1, line, 1),
    options: {
      glyphMarginClassName: 'bp-glyph',
      lineNumberClassName: 'bp-line',
      overviewRuler: { color: '#ef4444', darkColor: '#ef4444', lightColor: '#ef4444', position: monaco.editor.OverviewRulerLane.Center }
    }
  })) as any
  const prev = bpDecorations.get(path) || []
  bpDecorations.set(path, editor.deltaDecorations(prev, newDecos))
}

function refreshPauseDecorations() {
  if (!editor) return
  const f = currentFile.value
  if (f && pausedFile.value !== f.path) return
  const key = pausedFile.value || f?.path || ''
  const line = pausedLine.value
  const newDecos = line > 0 ? [{
    range: new monaco.Range(line, 1, line, 1),
    options: {
      isWholeLine: true,
      className: 'pause-line',
      glyphMarginClassName: 'pause-glyph',
      overviewRuler: { color: '#fbbf24', darkColor: '#fbbf24', lightColor: '#fbbf24', position: monaco.editor.OverviewRulerLane.Full }
    }
  }] : []
  const prev = pauseDecorations.get(key) || []
  pauseDecorations.set(key, editor.deltaDecorations(prev, newDecos as any))
}

function clearPauseDecorations() {
  if (!editor) return
  const key = pausedFile.value
  if (!key) return
  const prev = pauseDecorations.get(key) || []
  pauseDecorations.set(key, editor.deltaDecorations(prev, [] as any))
}

async function startDebugging() {
  debugErr.value = ''
  debugStarting.value = true
  try {
    // 先调后端起 dlv
    await fetch(`/api/v1/projects/${projectId.value}/debug/start`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...(authStore.token ? { Authorization: `Bearer ${authStore.token}` } : {}) },
      body: JSON.stringify({})
    }).then(r => r.ok ? r.json() : r.json().then((j: any) => { throw new Error(j.error || '启动失败') }))
    // WS 连过去
    await dlv.connect(projectId.value, authStore.token)
    // 下发断点
    const all: { File: string; Line: number }[] = []
    for (const [fp, ls] of breakpoints) {
      for (const ln of ls) all.push({ File: absoluteFilePath(fp), Line: ln })
    }
    if (all.length > 0) await dlv.setBreakpoints(all)
    // 跑起来
    await dlv.continue()
  } catch (e: any) {
    debugErr.value = e?.message || '调试启动失败'
  } finally {
    debugStarting.value = false
  }
}

async function stopDebugging() {
  dlv.disconnect()
  // 停后端
  try {
    await fetch(`/api/v1/projects/${projectId.value}/debug/stop`, {
      method: 'POST',
      headers: authStore.token ? { Authorization: `Bearer ${authStore.token}` } : {}
    })
  } catch {}
  pausedFile.value = ''; pausedLine.value = 0
  debugStack.value = []; debugLocals.value = []; debugArgs.value = []
  clearPauseDecorations()
}

async function debugContinue() {
  try { await dlv.continue() } catch (e: any) { debugErr.value = e.message }
}
async function debugNext() {
  try { await dlv.stepOver() } catch (e: any) { debugErr.value = e.message }
}
async function debugStepInto() {
  try { await dlv.stepInto() } catch (e: any) { debugErr.value = e.message }
}
async function debugStepOut() {
  try { await dlv.stepOut() } catch (e: any) { debugErr.value = e.message }
}
async function debugPause() {
  try { await dlv.pause() } catch (e: any) { debugErr.value = e.message }
}

/** 切文件时刷新 decorations（断点只在当前 model 显示） */
function refreshCurrentFileDecorations() {
  const f = currentFile.value
  if (f) {
    refreshBpDecorations(f.path)
    // 如果暂停在当前文件
    if (pausedFile.value === f.path && pausedLine.value > 0) refreshPauseDecorations()
  }
}


async function saveCurrentFile() {
  const f = currentFile.value
  if (!f || saving.value || !isDirty(f)) return
  saving.value = true
  fileErr.value = ''
  try {
    await api.saveFile(projectId.value, f.path, f.content)
    f.original = f.content
    saveMsg.value = '已保存'
    setTimeout(() => { saveMsg.value = '' }, 1500)
  } catch (e: any) {
    fileErr.value = e.message
  } finally {
    saving.value = false
  }
}

// ---------- 预览 / 测试 ----------
const runState = ref<'stopped' | 'starting' | 'running' | 'failed'>('stopped')
const runUrls = ref<string[]>([])
const runLogs = ref<string[]>([])
const runLoading = ref(false)
const testing = ref(false)
const testOutput = ref('')
const testOK = ref(false)
const previewKey = ref(0)
const logEl = ref<HTMLElement | null>(null)
let runTimer: number | null = null

const pages = ref<{ path: string; label: string }[]>([{ path: '/', label: '首页' }])
const selectedPage = ref('/')
const entries = ref<{ dir: string; port: number; has_http: boolean }[]>([])
const selectedEntry = ref('')
const previewBase = computed(() => runUrls.value[0] || '')
const previewSrc = computed(() => {
  const base = previewBase.value.replace(/\/$/, '')
  if (!base) return ''
  const path = selectedPage.value || '/'
  return path === '/' ? base + '/' : base + path
})

const RUN_STATE_LABELS: Record<string, string> = {
  stopped: '未运行', starting: '启动中', running: '运行中', failed: '启动失败'
}
const runStateLabel = computed(() => RUN_STATE_LABELS[runState.value] || runState.value)
const runStateCls = computed(() => ({
  'bg-slate-800 text-slate-400': runState.value === 'stopped',
  'bg-indigo-500/20 text-indigo-300': runState.value === 'starting',
  'bg-emerald-500/20 text-emerald-300': runState.value === 'running',
  'bg-red-500/20 text-red-300': runState.value === 'failed'
}))

function applyRunStatus(s: { state: 'stopped' | 'starting' | 'running' | 'failed'; urls: string[]; logs: string[]; entry?: string }) {
  runState.value = s.state
  runUrls.value = s.urls || []
  runLogs.value = s.logs || []
  if (s.entry && (s.state === 'running' || s.state === 'starting')) {
    selectedEntry.value = s.entry
  }
  nextTick(() => {
    if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight
  })
}

async function refreshRun() {
  try {
    applyRunStatus(await api.runStatus(projectId.value))
  } catch {}
}

function startRunTimer() {
  stopRunTimer()
  refreshRun()
  runTimer = window.setInterval(refreshRun, 1500)
}

function stopRunTimer() {
  if (runTimer !== null) {
    window.clearInterval(runTimer)
    runTimer = null
  }
}

function resetRunState() {
  stopRunTimer()
  runState.value = 'stopped'
  runUrls.value = []
  runLogs.value = []
  testOutput.value = ''
  testOK.value = false
  previewKey.value = 0
  pages.value = [{ path: '/', label: '首页' }]
  selectedPage.value = '/'
  entries.value = []
  selectedEntry.value = ''
}

async function loadPages() {
  try {
    const r = await api.listPages(projectId.value)
    const list = (r.pages || []).filter(pg => pg && pg.path)
    pages.value = list.length ? list : [{ path: '/', label: '首页' }]
  } catch {
    pages.value = [{ path: '/', label: '首页' }]
  }
  if (!pages.value.some(pg => pg.path === selectedPage.value)) selectedPage.value = '/'
}

// 进入预览：加载页面列表，未启动时自动启动
async function enterPreview() {
  startRunTimer()
  await Promise.all([loadPages(), loadEntries()])
  try {
    const s = await api.runStatus(projectId.value)
    applyRunStatus(s)
    if (s.state === 'stopped') await startRun()
  } catch {}
}

async function loadEntries() {
  try {
    const r = await api.runEntries(projectId.value)
    entries.value = r.entries || []
  } catch {
    entries.value = []
  }
  if (entries.value.length > 0 && !entries.value.some(e => e.dir === selectedEntry.value)) {
    selectedEntry.value = entries.value[0].dir
  }
}

async function restartWithEntry() {
  if (!selectedEntry.value) return
  if (runState.value === 'running' || runState.value === 'starting') {
    await stopRun()
  }
  await startRun()
}

async function startRun() {
  runLoading.value = true
  runState.value = 'starting'
  try {
    applyRunStatus(await api.runProject(projectId.value, selectedEntry.value || ''))
  } catch (e: any) {
    runState.value = 'failed'
    runLogs.value.push('❌ ' + e.message)
  } finally {
    runLoading.value = false
    startRunTimer()
  }
}

async function stopRun() {
  try {
    applyRunStatus(await api.stopProject(projectId.value))
  } catch {}
  stopRunTimer()
}

async function runTests() {
  testing.value = true
  testOutput.value = ''
  try {
    const r = await api.testProject(projectId.value)
    testOK.value = r.ok
    testOutput.value = r.output || (r.ok ? '测试通过' : '测试失败')
  } catch (e: any) {
    testOK.value = false
    testOutput.value = '❌ ' + e.message
  } finally {
    testing.value = false
  }
}

function openPreview() {
  if (previewSrc.value) window.open(previewSrc.value, '_blank')
}

function logLineCls(line: string) {
  if (line.includes('❌') || line.includes('失败')) return 'text-red-400'
  if (line.includes('✅')) return 'text-emerald-400'
  if (line.startsWith('[')) return 'text-slate-400'
  return 'text-slate-300'
}

// ---------- 打包 / 下载 ----------
const pkgState = ref<'idle' | 'building' | 'success' | 'failed'>('idle')
const pkgLogs = ref<string[]>([])
const pkgArtifact = ref('')
const pkgSize = ref(0)
const pkgLoading = ref(false)
const pkgLogEl = ref<HTMLElement | null>(null)
let pkgTimer: number | null = null

const PKG_STATE_LABELS: Record<string, string> = {
  idle: '未打包', building: '打包中', success: '打包完成', failed: '打包失败'
}
const pkgStateLabel = computed(() => PKG_STATE_LABELS[pkgState.value] || pkgState.value)
const pkgStateCls = computed(() => ({
  'bg-slate-800 text-slate-400': pkgState.value === 'idle',
  'bg-indigo-500/20 text-indigo-300': pkgState.value === 'building',
  'bg-emerald-500/20 text-emerald-300': pkgState.value === 'success',
  'bg-red-500/20 text-red-300': pkgState.value === 'failed'
}))
const pkgDownloadUrl = computed(() =>
  pkgState.value === 'success' ? `/api/v1/projects/${projectId.value}/package/download` : ''
)

function applyPkgStatus(s: { state: 'idle' | 'building' | 'success' | 'failed'; logs: string[]; artifact: string; size: number }) {
  pkgState.value = s.state
  pkgLogs.value = s.logs || []
  pkgArtifact.value = s.artifact || ''
  pkgSize.value = s.size || 0
  nextTick(() => {
    if (pkgLogEl.value) pkgLogEl.value.scrollTop = pkgLogEl.value.scrollHeight
  })
}

async function refreshPackage() {
  try {
    applyPkgStatus(await api.packageStatus(projectId.value))
  } catch {}
}

function startPkgTimer() {
  stopPkgTimer()
  refreshPackage()
  pkgTimer = window.setInterval(refreshPackage, 1500)
}

function stopPkgTimer() {
  if (pkgTimer !== null) {
    window.clearInterval(pkgTimer)
    pkgTimer = null
  }
}

function resetPkgState() {
  stopPkgTimer()
  pkgState.value = 'idle'
  pkgLogs.value = []
  pkgArtifact.value = ''
  pkgSize.value = 0
}

async function startPackage() {
  pkgLoading.value = true
  pkgState.value = 'building'
  try {
    applyPkgStatus(await api.packageProject(projectId.value))
  } catch (e: any) {
    pkgState.value = 'failed'
    pkgLogs.value.push('❌ ' + e.message)
  } finally {
    pkgLoading.value = false
    startPkgTimer()
  }
}

function formatSize(bytes: number) {
  if (!bytes) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let value = bytes
  let i = 0
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024
    i++
  }
  return `${value.toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}


// ---------- 技术选型明细 ----------
const CATEGORY_LABELS: Record<string, string> = {
  language: '语言', framework: '框架', orm: 'ORM / 持久层',
  frontend: '前端', backend: '后端', database: '数据库', storage: '文件存储',
  cache: '缓存', registry: '注册中心', config: '配置中心', gateway: '网关',
  mq: '消息队列', ai: '大模型', vector: '向量库',
  build: '构建工具', state: '状态管理', network: '网络请求', ui: 'UI 组件库'
}

const currentStack = computed(() => store.stackById(store.current?.tech_stack || ''))
const currentFrontend = computed(() => store.frontendById(store.current?.frontend || ''))
const currentUIName = computed(() => {
  const ui = currentFrontend.value?.uis.find(u => u.id === store.current?.ui)
  return ui ? `${ui.name} ${ui.version}` : (store.current?.ui || '')
})

function groupByCategory(components: TechComponent[]) {
  const map: Record<string, TechComponent[]> = {}
  for (const c of components) {
    ;(map[c.category] ||= []).push(c)
  }
  return Object.entries(map).map(([category, items]) => ({
    category,
    label: CATEGORY_LABELS[category] || category,
    items
  }))
}

const groupedComponents = computed(() => groupByCategory(currentStack.value?.components || []))

const groupedFrontendComponents = computed(() => {
  const components = [...(currentFrontend.value?.components || [])]
  const ui = currentFrontend.value?.uis.find(u => u.id === store.current?.ui)
  if (ui) {
    components.push({ category: 'ui', name: ui.name, version: ui.version })
  }
  return groupByCategory(components)
})

// 新建时用户手动覆盖的技术选型
const customTechItems = computed<CustomTechItem[]>(() => {
  try {
    const list = JSON.parse(store.current?.custom_tech || '[]')
    return Array.isArray(list) ? list : []
  } catch {
    return []
  }
})

const groupedCustomTech = computed(() =>
  groupByCategory(customTechItems.value.map(c => ({
    category: c.category,
    name: c.name,
    version: c.version,
    note: c.note
  })))
)

// ---------- Evolution selection + Diff ----------
const selectedEvo = ref<Evolution | null>(null)
const showHistory = ref(false)
const diffContent = ref('')
const diffLoading = ref(false)

async function loadDiff() {
  if (!selectedEvo.value) { diffContent.value = ''; return }
  diffLoading.value = true
  try {
    // HEAD 相对于 parent 的 diff
    const p = await api.gitDiff(projectId.value)
    diffContent.value = p.diff || '(无 diff — 可能是初始 commit)'
  } catch (e: any) {
    diffContent.value = '加载失败: ' + e.message
  } finally {
    diffLoading.value = false
  }
}

watch(selectedEvo, () => { if (activeTab.value === 'diff') loadDiff() })
watch(activeTab, (v) => {
  if (v === 'diff') loadDiff()
  if (v === 'design' && !design.value && !designLoading.value) loadDesign()
  if (v === 'files') {
    if (allFiles.value.length === 0) loadFiles()
    else nextTick(() => { mountEditor(); syncEditor() })
  } else {
    disposeEditor()
  }
  if (v === 'run') enterPreview()
  else stopRunTimer()
  if (v === 'package') startPkgTimer()
  else stopPkgTimer()
})

// ---------- 系统详细设计图 ----------
const design = ref<DesignResult | null>(null)
const designLoading = ref(false)
const designErr = ref('')
let designRenderSeq = 0

async function loadDesign() {
  try {
    const r = await api.getDesign(projectId.value)
    design.value = r.design || null
    if (design.value) await renderDesignDiagrams()
  } catch {
    // 未生成或后端不可用时静默忽略
  }
}

async function generateDesign() {
  designLoading.value = true
  designErr.value = ''
  try {
    design.value = await api.generateDesign(projectId.value)
    await renderDesignDiagrams()
  } catch (e: any) {
    designErr.value = e.message || '生成设计图失败'
  } finally {
    designLoading.value = false
  }
}

async function renderDesignDiagrams() {
  await nextTick()
  const list = design.value?.diagrams || []
  for (let i = 0; i < list.length; i++) {
    const el = document.getElementById(`design-diagram-${i}`)
    if (!el) continue
    el.innerHTML = ''
    try {
      const id = `design-svg-${Date.now()}-${designRenderSeq++}`
      const { svg } = await mermaid.render(id, list[i].mermaid)
      el.innerHTML = svg
    } catch {
      const pre = document.createElement('pre')
      pre.className = 'text-xs text-amber-300 whitespace-pre-wrap p-2'
      pre.textContent = '图表渲染失败，Mermaid 源码：\n' + list[i].mermaid
      el.appendChild(pre)
    }
  }
}

function diagramTypeLabel(t: string) {
  const labels: Record<string, string> = {
    architecture: '架构图',
    module: '模块图',
    er: '数据模型 ER 图',
    sequence: '时序图'
  }
  return labels[t] || t
}

// ---------- Chat ----------
interface Msg { role: 'user' | 'assistant'; content: string }
const messages = ref<Msg[]>([])
const instruction = ref('')
const triggerType = ref('maintain')
const evolving = ref(false)
const elapsed = ref(0)
let elapsedTimer: number | undefined

const elapsedText = computed(() => {
  const total = elapsed.value
  const time = total < 60 ? `${total}s` : `${Math.floor(total / 60)}m${total % 60}s`
  return `Kilnix 演进中... ${time}（复杂需求可能需要几分钟）`
})

function startElapsed() {
  elapsed.value = 0
  stopElapsed()
  elapsedTimer = window.setInterval(() => { elapsed.value += 1 }, 1000)
}

function stopElapsed() {
  if (elapsedTimer !== undefined) {
    window.clearInterval(elapsedTimer)
    elapsedTimer = undefined
  }
}

onUnmounted(stopElapsed)

const quickPrompts = [
  '给博客加评论功能',
  '增加用户登录注册',
  '把所有接口加参数校验',
  '给前端加个深色模式切换'
]

async function send() {
  const text = instruction.value.trim()
  if (!text || evolving.value) return
  messages.value.push({ role: 'user', content: text })
  instruction.value = ''
  evolving.value = true
  startElapsed()
  try {
    const evo = await store.evolve(text, triggerType.value)
    messages.value.push({
      role: 'assistant',
      content: `✅ 演进完成！\n• Commit: ${shortHash(evo.commit_hash)}\n• 类型: ${evo.trigger_type}\n• 变更文件: ${evo.changed_files || '(无)'}`
    })
    selectedEvo.value = store.evolutions[0] || null
    // 演进后刷新文件树与编辑区
    if (activeTab.value === 'files') {
      resetWorkspace()
      await loadFiles()
    }
  } catch (e: any) {
    messages.value.push({ role: 'assistant', content: '❌ 演进失败: ' + e.message })
  } finally {
    evolving.value = false
    stopElapsed()
  }
}

onBeforeUnmount(() => {
  disposeEditor()
  clearDepFile()
  dlv.disconnect()
  stopRunTimer()
  stopPkgTimer()
})

// ---------- helpers ----------
const TRIGGER_LABELS: Record<string, string> = {
  create: '✨ 新增', maintain: '🔧 维护', fix: '🐛 修复', refactor: '♻️ 重构'
}
const TAG_CLASSES: Record<string, string> = {
  create: 'tag-create', maintain: 'tag-maintain', fix: 'tag-fix', refactor: 'tag-refactor'
}
const STATUS_LABELS: Record<string, string> = { init: '初始化', generating: '生成中', ready: '就绪', broken: '异常' }
const STATUS_CLASSES: Record<string, string> = {
  init: 'bg-slate-700 text-slate-300',
  generating: 'bg-indigo-500/20 text-indigo-300',
  ready: 'bg-emerald-500/20 text-emerald-300',
  broken: 'bg-red-500/20 text-red-300'
}
const triggerLabel = (s: string) => TRIGGER_LABELS[s] || s
const tagCls = (s: string) => TAG_CLASSES[s] || 'tag-maintain'
const statusLabel = (s: string) => STATUS_LABELS[s] || s
const statusCls = (s: string) => STATUS_CLASSES[s] || 'bg-slate-700 text-slate-300'

function shortHash(h: string) { return h.slice(0, 8) }
function timeAgo(iso: string) {
  const diff = (Date.now() - new Date(iso).getTime()) / 1000
  if (diff < 60) return '刚刚'
  if (diff < 3600) return `${Math.floor(diff / 60)}m`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h`
  return `${Math.floor(diff / 86400)}d`
}
</script>

<style scoped>
/* Markdown 预览（文件编辑区） */
.md-preview {
  padding: 24px 28px 56px;
  color: #cbd5e1;
  font-size: 14px;
  line-height: 1.8;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif;
  word-break: break-word;
}

.md-preview :deep(h1),
.md-preview :deep(h2),
.md-preview :deep(h3),
.md-preview :deep(h4),
.md-preview :deep(h5),
.md-preview :deep(h6) {
  color: #e2e8f0;
  font-weight: 700;
  line-height: 1.4;
  margin: 1.6em 0 0.7em;
}

.md-preview :deep(h1) {
  font-size: 26px;
  border-bottom: 1px solid #1e293b;
  padding-bottom: 10px;
}

.md-preview :deep(h2) {
  font-size: 21px;
  border-bottom: 1px solid #1e293b;
  padding-bottom: 8px;
}

.md-preview :deep(h3) { font-size: 18px; }
.md-preview :deep(h4) { font-size: 16px; }
.md-preview :deep(h5),
.md-preview :deep(h6) { font-size: 14px; }

.md-preview :deep(p) { margin: 0.8em 0; }
.md-preview :deep(a) { color: #818cf8; text-decoration: none; }
.md-preview :deep(a:hover) { text-decoration: underline; }
.md-preview :deep(strong) { color: #f1f5f9; }

.md-preview :deep(ul),
.md-preview :deep(ol) {
  margin: 0.8em 0;
  padding-left: 1.6em;
}

.md-preview :deep(li) { margin: 0.3em 0; }

.md-preview :deep(blockquote) {
  margin: 1em 0;
  padding: 8px 16px;
  border-left: 3px solid #4f46e5;
  background: #0f172a;
  color: #94a3b8;
  border-radius: 0 6px 6px 0;
}

.md-preview :deep(hr) {
  border: none;
  border-top: 1px solid #1e293b;
  margin: 1.6em 0;
}

.md-preview :deep(code) {
  padding: 2px 6px;
  border-radius: 4px;
  background: #1e293b;
  color: #f472b6;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.9em;
}

.md-preview :deep(.md-pre) {
  margin: 1em 0;
  padding: 14px 16px;
  border-radius: 8px;
  background: #0f172a;
  border: 1px solid #1e293b;
  overflow-x: auto;
}

.md-preview :deep(.md-pre code) {
  padding: 0;
  background: transparent;
  color: #e2e8f0;
  font-size: 13px;
  line-height: 1.6;
}

.md-preview :deep(table) {
  width: 100%;
  border-collapse: collapse;
  margin: 1em 0;
  font-size: 13px;
}

.md-preview :deep(th),
.md-preview :deep(td) {
  border: 1px solid #1e293b;
  padding: 7px 10px;
  text-align: left;
}

.md-preview :deep(th) {
  background: #0f172a;
  color: #e2e8f0;
  font-weight: 600;
}

.md-preview :deep(img) {
  max-width: 100%;
  border-radius: 6px;
}
</style>
