import type { Lang } from "./assets";

export interface McpAnchor {
  id: string;
  label: string;
}

export interface McpClientConfig {
  id: "claude-code" | "codex-cli" | "cursor" | "claude-desktop" | "generic";
  name: string;
  target: string;
  mode: string;
  command?: string;
  config: string;
  note: string;
}

export interface McpPageCopy {
  eyebrow: string;
  title: string;
  subtitle: string;
  quickLabel: string;
  quickCommand: string;
  quickNote: string;
  primaryCta: string;
  secondaryCta: string;
  backHome: string;
  anchors: McpAnchor[];
  specStrip: Array<{ label: string; value: string }>;
  setup: {
    id: string;
    eyebrow: string;
    title: string;
    description: string;
    steps: Array<{ code: string; title: string; description: string; command?: string }>;
  };
  lifecycle: {
    id: string;
    eyebrow: string;
    title: string;
    description: string;
    valueLabel: string;
    behaviorLabel: string;
    bestForLabel: string;
    modes: Array<{ value: string; title: string; description: string; bestFor: string }>;
    note: string;
  };
  clients: {
    id: string;
    eyebrow: string;
    title: string;
    description: string;
    targetLabel: string;
    commandLabel: string;
    configLabel: string;
    configs: McpClientConfig[];
  };
  tools: {
    id: string;
    eyebrow: string;
    title: string;
    description: string;
    nameLabel: string;
    purposeLabel: string;
    items: Array<{ name: string; title: string; description: string }>;
  };
  resources: {
    id: string;
    eyebrow: string;
    title: string;
    description: string;
    uriLabel: string;
    purposeLabel: string;
    items: Array<{ uri: string; title: string; description: string }>;
  };
  security: {
    id: string;
    eyebrow: string;
    title: string;
    description: string;
    categoriesLabel: string;
    categories: string[];
    modelLabel: string;
    modelSteps: string[];
    points: Array<{ title: string; description: string }>;
    auditNote: string;
  };
  footerCta: {
    title: string;
    description: string;
    primary: string;
    secondary: string;
  };
}

const commonJson = `{
  "mcpServers": {
    "sonar": {
      "command": "sonar",
      "args": ["mcp", "--when-closed=launch"]
    }
  }
}`;

const commonHeadlessCommand =
  'SONAR_MCP_HEADLESS_ROOTS="$HOME/Documents,$HOME/Projects" sonar mcp --when-closed=headless --allow-headless-roots';

const zh: McpPageCopy = {
  eyebrow: "SONAR 1.0 / AI SAFE FILE GATEWAY",
  title: "让 AI 像访问本地文件一样，访问所有存储与设备。",
  subtitle:
    "Claude Code、Codex CLI、Cursor 与 Claude Desktop 通过标准 MCP 访问本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端。权限、敏感路径与审计始终由 Sonar 管控。",
  quickLabel: "QUICK START",
  quickCommand: "sonar mcp --when-closed=launch",
  quickNote: "默认行为等同 launch；Linux 无图形会话时默认使用 headless，也可显式指定。",
  primaryCta: "查看配置文档",
  secondaryCta: "返回首页",
  backHome: "返回首页",
  anchors: [
    { id: "setup", label: "三步接入" },
    { id: "lifecycle", label: "进程生命周期" },
    { id: "clients", label: "客户端配置" },
    { id: "tools", label: "6 个工具" },
    { id: "resources", label: "4 个资源" },
    { id: "security", label: "安全模型" },
  ],
  specStrip: [
    { label: "TRANSPORT", value: "Unix Socket / Named Pipe" },
    { label: "DEFAULT", value: "OFF · READ-ONLY" },
    { label: "TOOLS", value: "6" },
    { label: "RESOURCES", value: "4" },
  ],
  setup: {
    id: "setup",
    eyebrow: "01 / SETUP",
    title: "三步接入，不暴露公网端口。",
    description: "先在 Sonar 内启用并授权，再把客户端指向标准 stdio 桥接命令 sonar mcp。",
    steps: [
      {
        code: "01",
        title: "启用网关",
        description: "打开「设置 → AI 网关（MCP）」并启用主开关。网关默认关闭，开启后默认模式为 read_only。",
      },
      {
        code: "02",
        title: "授权设备与文件夹",
        description:
          "按设备授权并只添加需要开放的目录，不要直接开放整个用户目录；远程设备可浏览目录后添加。",
      },
      {
        code: "03",
        title: "写入或复制客户端配置",
        description: "在「AI 客户端」一键写入配置（保留已有 MCP 服务器），或从下方 5 套配置手动添加。",
        command: "sonar mcp --when-closed=launch",
      },
    ],
  },
  lifecycle: {
    id: "lifecycle",
    eyebrow: "02 / LIFECYCLE",
    title: "--when-closed：桌面未运行时怎么处理。",
    description:
      "sonar mcp 优先连接正在运行的 Sonar 内置网关；只有发现不到网关时，才按 --when-closed 指定的模式处理。",
    valueLabel: "--when-closed",
    behaviorLabel: "行为",
    bestForLabel: "适用场景",
    modes: [
      {
        value: "launch",
        title: "静默拉起 Sonar 托盘",
        description: "桌面未运行时拉起 Sonar 托盘并等待网关就绪，再桥接 stdio；这是默认行为。",
        bestFor: "日常桌面使用；客户端可能先于 Sonar 启动。",
      },
      {
        value: "headless",
        title: "隔离只读引擎",
        description:
          "不启动桌面，直接运行隔离只读的 stdio MCP 引擎。配置中 MCP 关闭时，需配合 --allow-headless-roots 与 SONAR_MCP_HEADLESS_ROOTS 临时开启只读访问。",
        bestFor: "Linux 服务器、无桌面环境或容器。",
      },
      {
        value: "error",
        title: "立即报错",
        description: "桌面未运行时直接返回错误，不拉起进程，也不降级到 headless。",
        bestFor: "要求网关必须运行在已授权 GUI 会话中的环境。",
      },
    ],
    note: "headless 只读引擎不会自动开放整个磁盘；配置中 MCP 原本关闭时，必须显式传入 --allow-headless-roots，才会用配置的索引根目录加上 SONAR_MCP_HEADLESS_ROOTS 临时补充的目录开启本次只读访问。",
  },
  clients: {
    id: "clients",
    eyebrow: "03 / CLIENT CONFIGS",
    title: "5 套可复制客户端配置。",
    description:
      "设置页会自动写入支持的客户端并备份原文件；下面是等价的命令行或配置文件。Windows 请将 sonar 替换为 sonar-cli.exe 的完整路径。",
    targetLabel: "配置位置",
    commandLabel: "命令",
    configLabel: "配置",
    configs: [
      {
        id: "claude-code",
        name: "Claude Code",
        target: "~/.claude.json",
        mode: "CLI / USER SCOPE",
        command:
          "claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch",
        config: `{
  "mcpServers": {
    "sonar": {
      "type": "stdio",
      "command": "sonar",
      "args": ["mcp", "--when-closed=launch"]
    }
  }
}`,
        note: "写入前备份已有 ~/.claude.json，并保留其他 MCP 服务器。",
      },
      {
        id: "codex-cli",
        name: "Codex CLI",
        target: "~/.codex/config.toml",
        mode: "CLI / TOML",
        command: "codex mcp add sonar -- sonar mcp --when-closed=launch",
        config: `[mcp_servers.sonar]
command = "sonar"
args = ["mcp", "--when-closed=launch"]
`,
        note: "自动写入时只修改 [mcp_servers.sonar]，不改动其他表。",
      },
      {
        id: "cursor",
        name: "Cursor",
        target: "~/.cursor/mcp.json",
        mode: "JSON / MCP SERVERS",
        config: commonJson,
        note: "设置页会合并 JSON 并保留其他 MCP 服务器；也可从 Cursor → Settings → MCP 添加。",
      },
      {
        id: "claude-desktop",
        name: "Claude Desktop",
        target:
          "macOS: ~/Library/Application Support/Claude/claude_desktop_config.json\nWindows: %APPDATA%\\Claude\\claude_desktop_config.json\nLinux: ~/.config/Claude/claude_desktop_config.json",
        mode: "JSON / MCP SERVERS",
        config: commonJson,
        note: "修改后重启 Claude Desktop；Sonar 写入前会生成 .bak 备份。",
      },
      {
        id: "generic",
        name: "Generic stdio / Headless",
        target: "任意支持 stdio MCP 的客户端或 Linux 服务器",
        mode: "JSON / ENV",
        command: commonHeadlessCommand,
        config: `{
  "mcpServers": {
    "sonar": {
      "command": "sonar",
      "args": ["mcp", "--when-closed=headless", "--allow-headless-roots"],
      "env": {
        "SONAR_MCP_HEADLESS_ROOTS": "/Users/you/Documents,/Users/you/Projects"
      }
    }
  }
}`,
        note: "headless 模式只读；--allow-headless-roots 仅用配置索引根目录和 SONAR_MCP_HEADLESS_ROOTS 补充目录开启本次访问。",
      },
    ],
  },
  tools: {
    id: "tools",
    eyebrow: "04 / TOOLS",
    title: "6 个只读工具，除暂存引用外不改动源文件。",
    description: "每次调用先过策略守卫，再写入本地审计；返回内容统一标记为不可信数据。",
    nameLabel: "工具",
    purposeLabel: "规范",
    items: [
      {
        name: "sonar_list_hosts",
        title: "List authorized hosts",
        description: "仅列出已授权主机、权限与能力；可用 include_offline 包含离线主机。",
      },
      {
        name: "sonar_search",
        title: "Search files",
        description: "在授权主机内搜索或实时扫描；结果逐项经过允许列表过滤，默认 20、最大 50 条。",
      },
      {
        name: "sonar_list_dir",
        title: "List directory",
        description: "列出受保护目录、压缩包内部列表或虚拟微信资源列表；带不透明游标分页。",
      },
      {
        name: "sonar_stat",
        title: "Stat path",
        description: "返回授权文件或目录的紧凑元数据；路径规范化与敏感路径检查同样生效。",
      },
      {
        name: "sonar_read_file",
        title: "Read file",
        description:
          "在字节 / 行 / 页 / 图片分辨率预算内读取文本、Markdown、CSV、Excel、Word、PDF、图片、压缩包成员或微信内容。",
      },
      {
        name: "sonar_space_stage",
        title: "Stage in Staging Area",
        description: "添加、列出或移除暂存区引用；不修改源文件，后续复制 / 移动 / 删除仍需用户在 UI 确认。",
      },
    ],
  },
  resources: {
    id: "resources",
    eyebrow: "05 / RESOURCES",
    title: "4 个资源入口，供 AI 客户端订阅上下文。",
    description: "资源同样经过授权与审计，返回 JSON、文本或受预算约束的二进制内容。",
    uriLabel: "URI",
    purposeLabel: "规范",
    items: [
      {
        uri: "sonar://hosts",
        title: "Authorized hosts",
        description: "当前已授权主机 JSON 列表，含权限、能力与在线状态。",
      },
      {
        uri: "sonar://space",
        title: "Staging Area",
        description: "当前暂存区条目的 JSON 列表，不修改源文件。",
      },
      {
        uri: "sonar://host/{host_id}/{path}",
        title: "Host file",
        description: "以安全默认分页读取授权文件；敏感路径、符号链接逃逸与越界根目录都会拒绝。",
      },
      {
        uri: "sonar://wechat/{filter}",
        title: "WeChat resources",
        description: "按 all / files / images / videos 列出已启用的只读微信资源；未开启时拒绝。",
      },
    ],
  },
  security: {
    id: "security",
    eyebrow: "06 / SECURITY MODEL",
    title: "硬编码敏感路径，叠加允许列表与本地审计。",
    description:
      "路径在进入任何 Provider 之前统一规范化、解析符号链接并做敏感类别判定；敏感路径先于允许列表拦截，仅 Sonar 控制面永不可豁免。",
    categoriesLabel: "8 类硬编码敏感路径",
    categories: [
      "Sonar 配置与数据目录（控制面，永不可豁免）",
      ".ssh 私钥、known_hosts 与远程凭据目录",
      "云与代码托管凭据（.aws / .kube / .docker / gcloud / gh / .netrc 等）",
      "系统钥匙串、1Password、Bitwarden 与 .kdbx",
      "浏览器登录数据、Cookie 与 Firefox 凭据",
      ".env、私钥、证书、service-account JSON（.env.example 等模板除外）",
      "系统目录（/System、/Library、/etc、/usr、Windows、Program Files 等）",
      "远程主机上的 .ssh / .aws / .gnupg / .kube 与密钥文件",
    ],
    modelLabel: "判定顺序 / FAIL CLOSED",
    modelSteps: [
      "01  主机权限：未配置、deny 或网关关闭 → 拒绝",
      "02  模式检查：写入需 safe_write + host read_write；MCP 默认 read_only",
      "03  规范路径：展开 ~、清理路径、解析符号链接与最长已存在祖先",
      "04  控制面拦截：Sonar 配置 / 数据目录永远不可豁免",
      "05  敏感黑名单：8 类硬编码规则；denylist_exceptions 支持精确 / 前缀 / glob，且不能绕过控制面",
      "06  根目录边界：按路径分隔符边界校验；符号链接逃逸 → 拒绝",
      "07  执行与审计：允许、拒绝与错误写入 operation_logs，结果标记 untrusted_content",
    ],
    points: [
      {
        title: "默认关闭，开启后默认只读",
        description: "MCP 网关先关闭；开启后全局模式默认 read_only，工具面目前全部只读，仅暂存区引用会写入引用列表。",
      },
      {
        title: "仅本机通信，可选回环 HTTP",
        description:
          "macOS / Linux 使用 0600 Unix Socket，Windows 使用 Named Pipe；可选 Streamable HTTP 只绑定 127.0.0.1，强制校验 Host、Origin 与 Bearer Token。",
      },
      {
        title: "预算与 iCloud 隐私边界",
        description:
          "文本 / Word / Excel / PDF / 图片 / 压缩包 / .dat 统一受限；CloudOnly 文件不会静默下载，除非显式请求 materialize_icloud。",
      },
    ],
    auditNote:
      "每次允许、拒绝与错误都写入 operation_logs（source = mcp），并在「设置 → AI 网关（MCP）→ 审计」中可筛选查看。",
  },
  footerCta: {
    title: "先把权限关好，再让 AI 开始工作。",
    description: "配置文件默认关闭且只读；你始终可以按设备、目录与审计记录收回访问权。",
    primary: "下载 Sonar 1.0",
    secondary: "查看配置文档",
  },
};

const en: McpPageCopy = {
  eyebrow: "SONAR 1.0 / AI SAFE FILE GATEWAY",
  title: "Give AI local-file access to every storage and device.",
  subtitle:
    "Claude Code, Codex CLI, Cursor and Claude Desktop reach local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone share endpoints through standard MCP. Sonar keeps permissions, sensitive paths and audit under control.",
  quickLabel: "QUICK START",
  quickCommand: "sonar mcp --when-closed=launch",
  quickNote: "The default behaves as launch; Linux without a graphical session defaults to headless, or you can select it explicitly.",
  primaryCta: "Read setup docs",
  secondaryCta: "Back to home",
  backHome: "Back to home",
  anchors: [
    { id: "setup", label: "Setup" },
    { id: "lifecycle", label: "Lifecycle" },
    { id: "clients", label: "Client configs" },
    { id: "tools", label: "6 tools" },
    { id: "resources", label: "4 resources" },
    { id: "security", label: "Security model" },
  ],
  specStrip: [
    { label: "TRANSPORT", value: "Unix Socket / Named Pipe" },
    { label: "DEFAULT", value: "OFF · READ-ONLY" },
    { label: "TOOLS", value: "6" },
    { label: "RESOURCES", value: "4" },
  ],
  setup: {
    id: "setup",
    eyebrow: "01 / SETUP",
    title: "Three steps, no public port.",
    description: "Enable and authorize inside Sonar first, then point your client at the standard stdio bridge command sonar mcp.",
    steps: [
      {
        code: "01",
        title: "Enable the gateway",
        description:
          "Open Settings → AI Gateway (MCP) and enable the master switch. The gateway is off by default and starts in read_only mode.",
      },
      {
        code: "02",
        title: "Authorize devices and folders",
        description:
          "Grant per device and only add the directories that need exposure; avoid opening the whole home directory. Remote devices can be browsed before adding.",
      },
      {
        code: "03",
        title: "Write or copy a client config",
        description:
          "Use AI Clients to write a config while preserving existing MCP servers, or add one of the five copyable configs below by hand.",
        command: "sonar mcp --when-closed=launch",
      },
    ],
  },
  lifecycle: {
    id: "lifecycle",
    eyebrow: "02 / LIFECYCLE",
    title: "--when-closed: what happens when the desktop is not running.",
    description:
      "sonar mcp connects to the running Sonar gateway first; only when no gateway is found does it apply the --when-closed mode.",
    valueLabel: "--when-closed",
    behaviorLabel: "Behavior",
    bestForLabel: "Best for",
    modes: [
      {
        value: "launch",
        title: "Silently launch Sonar tray",
        description: "Launches the Sonar tray when needed, waits for the built-in gateway and bridges stdio. This is the default.",
        bestFor: "Daily desktop use where the client may start before Sonar.",
      },
      {
        value: "headless",
        title: "Isolated read-only engine",
        description:
          "Runs an isolated read-only stdio MCP engine without launching the desktop. When MCP is disabled in config, combine --allow-headless-roots with SONAR_MCP_HEADLESS_ROOTS to opt in for this session.",
        bestFor: "Linux servers, headless machines or containers.",
      },
      {
        value: "error",
        title: "Fail immediately",
        description: "Returns an error when the desktop is not running; never launches it and never downgrades to headless.",
        bestFor: "Environments that require an authorized GUI session.",
      },
    ],
    note: "The headless read-only engine never opens the whole disk automatically. If MCP is disabled in config, --allow-headless-roots is required to enable one-session read-only access to configured index roots plus directories supplied by SONAR_MCP_HEADLESS_ROOTS.",
  },
  clients: {
    id: "clients",
    eyebrow: "03 / CLIENT CONFIGS",
    title: "Five copyable client configurations.",
    description:
      "Settings writes supported clients automatically and backs up their config; the equivalents below are ready to copy. On Windows, replace sonar with the full path to sonar-cli.exe.",
    targetLabel: "Config location",
    commandLabel: "Command",
    configLabel: "Config",
    configs: [
      {
        id: "claude-code",
        name: "Claude Code",
        target: "~/.claude.json",
        mode: "CLI / USER SCOPE",
        command:
          "claude mcp add --transport stdio --scope user sonar -- sonar mcp --when-closed=launch",
        config: `{
  "mcpServers": {
    "sonar": {
      "type": "stdio",
      "command": "sonar",
      "args": ["mcp", "--when-closed=launch"]
    }
  }
}`,
        note: "Backs up the existing ~/.claude.json and preserves other MCP servers.",
      },
      {
        id: "codex-cli",
        name: "Codex CLI",
        target: "~/.codex/config.toml",
        mode: "CLI / TOML",
        command: "codex mcp add sonar -- sonar mcp --when-closed=launch",
        config: `[mcp_servers.sonar]
command = "sonar"
args = ["mcp", "--when-closed=launch"]
`,
        note: "Automatic setup edits only [mcp_servers.sonar] and leaves other tables untouched.",
      },
      {
        id: "cursor",
        name: "Cursor",
        target: "~/.cursor/mcp.json",
        mode: "JSON / MCP SERVERS",
        config: commonJson,
        note: "Settings merges JSON and preserves other MCP servers; you can also add it from Cursor → Settings → MCP.",
      },
      {
        id: "claude-desktop",
        name: "Claude Desktop",
        target:
          "macOS: ~/Library/Application Support/Claude/claude_desktop_config.json\nWindows: %APPDATA%\\Claude\\claude_desktop_config.json\nLinux: ~/.config/Claude/claude_desktop_config.json",
        mode: "JSON / MCP SERVERS",
        config: commonJson,
        note: "Restart Claude Desktop after editing; Sonar writes a .bak backup first.",
      },
      {
        id: "generic",
        name: "Generic stdio / Headless",
        target: "Any stdio MCP client or Linux server",
        mode: "JSON / ENV",
        command: commonHeadlessCommand,
        config: `{
  "mcpServers": {
    "sonar": {
      "command": "sonar",
      "args": ["mcp", "--when-closed=headless", "--allow-headless-roots"],
      "env": {
        "SONAR_MCP_HEADLESS_ROOTS": "/Users/you/Documents,/Users/you/Projects"
      }
    }
  }
}`,
        note: "Headless is read-only; --allow-headless-roots grants this session access only to configured index roots and directories added by SONAR_MCP_HEADLESS_ROOTS.",
      },
    ],
  },
  tools: {
    id: "tools",
    eyebrow: "04 / TOOLS",
    title: "Six read-only tools that leave sources untouched except for staging references.",
    description: "Every call passes the policy guard and writes local audit; returned content is marked as untrusted.",
    nameLabel: "Tool",
    purposeLabel: "Contract",
    items: [
      {
        name: "sonar_list_hosts",
        title: "List authorized hosts",
        description: "Lists only authorized hosts, permissions and capabilities; include_offline can include offline hosts.",
      },
      {
        name: "sonar_search",
        title: "Search files",
        description: "Searches or scans an authorized host; every result passes the allowlist, default 20 and max 50 hits.",
      },
      {
        name: "sonar_list_dir",
        title: "List directory",
        description: "Lists guarded directories, archive members or virtual WeChat resources with opaque cursor pagination.",
      },
      {
        name: "sonar_stat",
        title: "Stat path",
        description: "Returns compact metadata for an authorized file or directory after path normalization and sensitive-path checks.",
      },
      {
        name: "sonar_read_file",
        title: "Read file",
        description:
          "Reads text, Markdown, CSV, Excel, Word, PDF, images, archive members or WeChat content within byte / line / page / image-resolution budgets.",
      },
      {
        name: "sonar_space_stage",
        title: "Stage in Staging Area",
        description: "Adds, lists or removes Staging Area references without touching source files; copy / move / delete still require UI confirmation.",
      },
    ],
  },
  resources: {
    id: "resources",
    eyebrow: "05 / RESOURCES",
    title: "Four resource endpoints for AI client context.",
    description: "Resources pass the same authorization and audit path and return JSON, text or budgeted binary content.",
    uriLabel: "URI",
    purposeLabel: "Contract",
    items: [
      {
        uri: "sonar://hosts",
        title: "Authorized hosts",
        description: "JSON list of authorized hosts with permissions, capabilities and online state.",
      },
      {
        uri: "sonar://space",
        title: "Staging Area",
        description: "JSON list of current Staging Area entries without changing source files.",
      },
      {
        uri: "sonar://host/{host_id}/{path}",
        title: "Host file",
        description: "Reads an authorized file with safe default paging; sensitive paths, symlink escapes and root boundary violations are rejected.",
      },
      {
        uri: "sonar://wechat/{filter}",
        title: "WeChat resources",
        description: "Lists enabled read-only WeChat resources by all / files / images / videos; rejected when disabled.",
      },
    ],
  },
  security: {
    id: "security",
    eyebrow: "06 / SECURITY MODEL",
    title: "Hardcoded sensitive paths, layered under allowlists and local audit.",
    description:
      "Paths are normalized, symlink-resolved and classified before reaching any provider; sensitive paths are blocked before the allowlist, and only the Sonar control plane can never be exempted.",
    categoriesLabel: "8 hardcoded sensitive-path categories",
    categories: [
      "Sonar config and data directories (control plane, never exemptible)",
      ".ssh keys, known_hosts and remote credential directories",
      "Cloud and code-hosting credentials (.aws / .kube / .docker / gcloud / gh / .netrc, etc.)",
      "System keychains, 1Password, Bitwarden and .kdbx",
      "Browser login data, cookies and Firefox credentials",
      ".env, private keys, certificates and service-account JSON (templates such as .env.example excluded)",
      "System directories (/System, /Library, /etc, /usr, Windows, Program Files, etc.)",
      "Remote-host .ssh / .aws / .gnupg / .kube and key files",
    ],
    modelLabel: "Evaluation order / FAIL CLOSED",
    modelSteps: [
      "01  Host permission: unconfigured, deny or gateway off → reject",
      "02  Mode check: writes require safe_write + host read_write; MCP defaults to read_only",
      "03  Normalize path: expand ~, clean the path, resolve symlinks and the longest existing ancestor",
      "04  Control-plane block: Sonar config / data directories are never exemptible",
      "05  Sensitive denylist: eight hardcoded categories; denylist_exceptions supports exact / prefix / glob and cannot bypass the control plane",
      "06  Root boundary: separator-aware boundary check; symlink escape → reject",
      "07  Execute and audit: allow, deny and error write to operation_logs; content is marked untrusted_content",
    ],
    points: [
      {
        title: "Off by default, read-only by default",
        description:
          "The MCP gateway starts off; after enabling, the global mode defaults to read_only and the current tool surface is read-only apart from Staging Area references.",
      },
      {
        title: "Local transport, optional loopback HTTP",
        description:
          "macOS / Linux use a 0600 Unix Socket and Windows uses a Named Pipe; optional Streamable HTTP binds 127.0.0.1 only and validates Host, Origin and Bearer Token.",
      },
      {
        title: "Budget and iCloud privacy boundary",
        description:
          "Text / Word / Excel / PDF / images / archives / .dat are all budgeted; CloudOnly files are never downloaded silently unless materialize_icloud is explicitly requested.",
      },
    ],
    auditNote:
      "Every allow, deny and error is written to operation_logs (source = mcp) and can be filtered under Settings → AI Gateway (MCP) → Audit.",
  },
  footerCta: {
    title: "Lock down permissions first. Then let AI work.",
    description: "The gateway is off and read-only by default; permissions remain revocable by device, folder and audit record.",
    primary: "Download Sonar 1.0",
    secondary: "Read setup docs",
  },
};

export const mcpCopyByLang: Record<Lang, McpPageCopy> = { zh, en };
