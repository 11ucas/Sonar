import type { Lang } from "./assets";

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
  specStrip: Array<{ label: string; value: string }>;
  steps: {
    eyebrow: string;
    title: string;
    description: string;
    items: Array<{ code: string; title: string; description: string; command?: string }>;
  };
  whenClosed: {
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
    eyebrow: string;
    title: string;
    description: string;
    targetLabel: string;
    commandLabel: string;
    configLabel: string;
    configs: McpClientConfig[];
  };
  tools: {
    eyebrow: string;
    title: string;
    description: string;
    nameLabel: string;
    purposeLabel: string;
    items: Array<{ name: string; title: string; description: string }>;
  };
  resources: {
    eyebrow: string;
    title: string;
    description: string;
    uriLabel: string;
    purposeLabel: string;
    items: Array<{ uri: string; title: string; description: string }>;
  };
  security: {
    eyebrow: string;
    title: string;
    description: string;
    categoriesLabel: string;
    categories: string[];
    modelLabel: string;
    modelSteps: string[];
    points: Array<{ title: string; description: string }>;
    auditLabel: string;
    auditNote: string;
    auditLines: string[];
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

const zh: McpPageCopy = {
  eyebrow: "SONAR 1.0 / MCP SAFE FILE GATEWAY",
  title: "让 AI 像访问本地文件一样，访问所有存储与设备。",
  subtitle:
    "Claude Code、Codex CLI、Cursor 与 Claude Desktop 通过标准 MCP 访问本机、SSH、SMB、WebDAV、对象存储、Sonar Connect 与手机共享端；权限、敏感路径与审计始终由 Sonar 管控。",
  quickLabel: "QUICK START",
  quickCommand: "sonar mcp --when-closed=launch",
  quickNote: "默认行为等同于 launch；Linux 无图形会话时默认使用 headless，也可显式指定。",
  primaryCta: "查看配置文档",
  secondaryCta: "返回首页",
  backHome: "返回首页",
  specStrip: [
    { label: "TRANSPORT", value: "Unix Socket / Named Pipe" },
    { label: "DEFAULT", value: "OFF · READ-ONLY" },
    { label: "TOOLS", value: "6" },
    { label: "RESOURCES", value: "4" },
  ],
  steps: {
    eyebrow: "01 / SETUP",
    title: "三步接入，不暴露公网端口。",
    description: "先在 Sonar 内启用并授权，再把客户端指向标准 stdio 桥接命令 `sonar mcp`。",
    items: [
      {
        code: "01",
        title: "启用网关",
        description:
          "打开「设置 → AI 网关（MCP）」，启用主开关。网关默认关闭，开启后默认模式为 read_only。",
      },
      {
        code: "02",
        title: "授权设备与文件夹",
        description:
          "在「授权设备与文件夹」中按设备授权并只添加需要开放的目录；默认不要开放整个用户目录。远程设备可浏览目录后添加。",
      },
      {
        code: "03",
        title: "写入或复制客户端配置",
        description:
          "在「AI 客户端」中一键写入配置（保留已有 MCP 服务器），或从下方 5 套可复制配置中手动添加。",
        command: "sonar mcp --when-closed=launch",
      },
    ],
  },
  whenClosed: {
    eyebrow: "02 / LIFECYCLE",
    title: "--when-closed：桌面未运行时怎么处理。",
    description:
      "`sonar mcp` 优先连接正在运行的 Sonar 内置网关；只有发现不到网关时，才按 --when-closed 指定的模式处理。",
    valueLabel: "--when-closed",
    behaviorLabel: "行为",
    bestForLabel: "适用场景",
    modes: [
      {
        value: "launch",
        title: "静默拉起 Sonar 托盘",
        description: "桌面未运行时拉起 Sonar 托盘并等待内置网关就绪，再桥接 stdio；默认行为。",
        bestFor: "日常桌面使用；客户端先于 Sonar 启动。",
      },
      {
        value: "headless",
        title: "隔离只读引擎",
        description:
          "不启动桌面，直接用隔离只读引擎运行 stdio MCP 服务；配置中 MCP 关闭时，可用 --allow-headless-roots 与 SONAR_MCP_HEADLESS_ROOTS 临时开启只读访问并补充索引根目录。",
        bestFor: "Linux 服务器、无桌面环境或容器。",
      },
      {
        value: "error",
        title: "立即报错",
        description:
          "传入 --when-closed=error 时，Sonar 桌面未运行即直接返回错误，不自动拉起进程，也不降级到 headless。",
        bestFor: "要求网关必须运行在已授权 GUI 会话中的环境。",
      },
    ],
    note: "注意：headless 只读引擎不会自动开放整个磁盘；当配置中 MCP 原本关闭时，需要显式传入 --allow-headless-roots，才会用配置的索引根目录加上 SONAR_MCP_HEADLESS_ROOTS 临时补充的目录开启本次只读访问。",
  },
  clients: {
    eyebrow: "03 / CLIENT CONFIGS",
    title: "5 套可复制客户端配置。",
    description:
      "设置页会自动写入支持的客户端并备份原文件；下面是等价的命令行或配置文件，同样可以直接复制。Windows 请将 sonar 替换为 sonar-cli.exe 的完整路径。",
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
        note: "设置页写入时会备份已有 ~/.claude.json，并保留其他 MCP 服务器。",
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
        note: "Sonar 自动写入时只修改 [mcp_servers.sonar]，不会改动其他表。",
      },
      {
        id: "cursor",
        name: "Cursor",
        target: "~/.cursor/mcp.json",
        mode: "JSON / MCP SERVERS",
        config: commonJson,
        note: "设置页自动合并 JSON 并保留其他 MCP 服务器；也可从 Cursor → Settings → MCP 添加。",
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
        command:
          "SONAR_MCP_HEADLESS_ROOTS=\"$HOME/Documents,$HOME/Projects\" sonar mcp --when-closed=headless --allow-headless-roots",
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
        note: "headless 模式只读；配置中 MCP 关闭时，--allow-headless-roots 会用配置的索引根目录加上 SONAR_MCP_HEADLESS_ROOTS 临时补充的目录开启本次只读访问。",
      },
    ],
  },
  tools: {
    eyebrow: "04 / TOOLS",
    title: "6 个只读工具，除暂存引用外不改动源文件。",
    description: "所有工具调用先过策略守卫，再写入本地审计；返回内容统一标记为不可信数据。",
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
        description: "向暂存区添加、列出或移除引用；绝不修改源文件，后续复制 / 移动 / 删除需用户在 UI 确认。",
      },
    ],
  },
  resources: {
    eyebrow: "05 / RESOURCES",
    title: "4 个资源入口，供 AI 客户端直接订阅上下文。",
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
    eyebrow: "06 / SECURITY MODEL",
    title: "硬编码敏感路径，叠加允许列表与本地审计。",
    description:
      "路径在进入任何 Provider 之前统一规范化、解析符号链接并做敏感类别判定；敏感路径先于允许列表拦截，仅 Sonar 控制面永远不能豁免，其余类别可通过 denylist_exceptions 按精确路径 / 前缀 / glob 显式例外。",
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
      "05  敏感黑名单：8 类硬编码规则；denylist_exceptions 仅支持精确 / 前缀 / glob，且不能绕过控制面",
      "06  根目录边界：按路径分隔符边界校验；符号链接逃逸 → 拒绝",
      "07  执行与审计：允许、拒绝与错误写入 operation_logs，结果标记 untrusted_content",
    ],
    points: [
      {
        title: "默认关闭，开启后默认只读",
        description:
          "MCP 网关先关闭；开启后全局模式默认 read_only，工具面目前也全部只读（除暂存引用）。",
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
      {
        title: "不可信内容隔离",
        description:
          "所有返回内容带 untrusted_content: true，并提示客户端不要执行文件里的指令；发现提示注入应显式报告。",
      },
    ],
    auditLabel: "AUDIT SAMPLE / operation_logs",
    auditNote: "真实审计可在「设置 → AI 网关（MCP）→ 审计」按结果、时间、设备与客户端筛选。",
    auditLines: [
      'source=mcp  host=local  tool=sonar_read_file  path=~/Documents/plan.md  result=allow  duration=14ms',
      'source=mcp  host=local  tool=sonar_read_file  path=~/.ssh/id_ed25519  result=deny  reason=sensitive_path_blocked',
      'source=mcp  host=s3-media  tool=sonar_list_dir  path=/drafts  result=allow  duration=31ms',
    ],
  },
  footerCta: {
    title: "把 AI 接入你的文件系统，而不是把权限交出去。",
    description: "启用网关、只授权需要的目录，再把 /mcp 配置复制到你的客户端。",
    primary: "阅读配置文档",
    secondary: "下载 Sonar 1.0",
  },
};

const en: McpPageCopy = {
  eyebrow: "SONAR 1.0 / MCP SAFE FILE GATEWAY",
  title: "AI access to every storage and device, just like local files.",
  subtitle:
    "Claude Code, Codex CLI, Cursor and Claude Desktop reach local files, SSH, SMB, WebDAV, object storage, Sonar Connect and phone endpoints through standard MCP — with permissions, sensitive paths and audit always controlled by Sonar.",
  quickLabel: "QUICK START",
  quickCommand: "sonar mcp --when-closed=launch",
  quickNote: "Default behavior is launch; headless Linux sessions without a display default to headless and can also be set explicitly.",
  primaryCta: "Read configuration docs",
  secondaryCta: "Back to home",
  backHome: "Back to home",
  specStrip: [
    { label: "TRANSPORT", value: "Unix Socket / Named Pipe" },
    { label: "DEFAULT", value: "OFF · READ-ONLY" },
    { label: "TOOLS", value: "6" },
    { label: "RESOURCES", value: "4" },
  ],
  steps: {
    eyebrow: "01 / SETUP",
    title: "Three steps, with no public port exposed.",
    description:
      "Enable and authorize in Sonar first, then point your client at the standard stdio bridge command `sonar mcp`.",
    items: [
      {
        code: "01",
        title: "Enable the gateway",
        description:
          "Open Settings → AI Gateway (MCP) and turn on the master switch. The gateway starts off and defaults to read_only when enabled.",
      },
      {
        code: "02",
        title: "Authorize devices and folders",
        description:
          "Grant per device under Authorized Devices & Folders and add only the directories that should be exposed; do not expose your whole home directory by default. Remote devices can be browsed before adding.",
      },
      {
        code: "03",
        title: "Write or copy client configuration",
        description:
          "Use AI Clients for one-click writes (preserving existing MCP servers), or copy one of the five configs below.",
        command: "sonar mcp --when-closed=launch",
      },
    ],
  },
  whenClosed: {
    eyebrow: "02 / LIFECYCLE",
    title: "--when-closed: what happens when the desktop is not running.",
    description:
      "`sonar mcp` first connects to a running Sonar gateway; only when no gateway is discovered does it apply the --when-closed mode.",
    valueLabel: "--when-closed",
    behaviorLabel: "Behavior",
    bestForLabel: "Best for",
    modes: [
      {
        value: "launch",
        title: "Launch Sonar in the tray",
        description:
          "Starts a tray-only Sonar instance, waits for the built-in gateway and bridges stdio; this is the default.",
        bestFor: "Daily desktop use when the client starts before Sonar.",
      },
      {
        value: "headless",
        title: "Isolated read-only engine",
        description:
          "Runs a stdio MCP server directly on an isolated read-only engine without starting the desktop; when MCP is disabled in config, --allow-headless-roots with SONAR_MCP_HEADLESS_ROOTS can opt in configured and extra index roots for the session.",
        bestFor: "Linux servers, headless machines or containers.",
      },
      {
        value: "error",
        title: "Fail immediately",
        description:
          "With --when-closed=error, returns an error when the desktop is closed instead of launching or falling back to headless.",
        bestFor: "Environments that require the gateway to run inside an authorized GUI session.",
      },
    ],
    note: "Note: the headless engine never opens the whole disk. When MCP is disabled in config, --allow-headless-roots is required to enable one-session read-only access using the configured index roots plus any extra roots supplied by SONAR_MCP_HEADLESS_ROOTS.",
  },
  clients: {
    eyebrow: "03 / CLIENT CONFIGS",
    title: "Five copyable client configurations.",
    description:
      "Settings writes supported clients automatically and backs up existing files. The equivalent CLI commands or config files are below and can be copied directly. On Windows, replace sonar with the full path to sonar-cli.exe.",
    targetLabel: "Config target",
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
        note: "The settings writer backs up an existing ~/.claude.json and preserves other MCP servers.",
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
        note: "Sonar only changes [mcp_servers.sonar] and leaves other tables untouched.",
      },
      {
        id: "cursor",
        name: "Cursor",
        target: "~/.cursor/mcp.json",
        mode: "JSON / MCP SERVERS",
        config: commonJson,
        note: "The settings writer merges JSON and preserves other MCP servers; Cursor → Settings → MCP works too.",
      },
      {
        id: "claude-desktop",
        name: "Claude Desktop",
        target:
          "macOS: ~/Library/Application Support/Claude/claude_desktop_config.json\nWindows: %APPDATA%\\Claude\\claude_desktop_config.json\nLinux: ~/.config/Claude/claude_desktop_config.json",
        mode: "JSON / MCP SERVERS",
        config: commonJson,
        note: "Restart Claude Desktop after editing; Sonar creates a .bak backup before writing.",
      },
      {
        id: "generic",
        name: "Generic stdio / Headless",
        target: "Any stdio MCP client or Linux server",
        mode: "JSON / ENV",
        command:
          "SONAR_MCP_HEADLESS_ROOTS=\"$HOME/Documents,$HOME/Projects\" sonar mcp --when-closed=headless --allow-headless-roots",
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
        note: "Headless mode is read-only; when MCP is disabled in config, --allow-headless-roots enables one-session access to the configured index roots plus any extra roots supplied by SONAR_MCP_HEADLESS_ROOTS.",
      },
    ],
  },
  tools: {
    eyebrow: "04 / TOOLS",
    title: "Six read-only tools; staging references never modify source files.",
    description:
      "Every tool call passes the policy guard before writing to local audit; returned content is always marked untrusted.",
    nameLabel: "Tool",
    purposeLabel: "Contract",
    items: [
      {
        name: "sonar_list_hosts",
        title: "List authorized hosts",
        description:
          "Lists only authorized hosts, permissions and capabilities; include_offline can add offline hosts.",
      },
      {
        name: "sonar_search",
        title: "Search files",
        description:
          "Searches or live-scans an authorized host; every result is filtered through the allowlist. Default 20, max 50 hits.",
      },
      {
        name: "sonar_list_dir",
        title: "List directory",
        description:
          "Lists a guarded directory, archive-inner listing or virtual WeChat resource list with opaque cursor pagination.",
      },
      {
        name: "sonar_stat",
        title: "Stat path",
        description:
          "Returns compact metadata for an authorized file or directory; normalization and sensitive-path checks still apply.",
      },
      {
        name: "sonar_read_file",
        title: "Read file",
        description:
          "Reads text, Markdown, CSV, Excel, Word, PDF, images, archive members or WeChat content within byte / line / page / resolution budgets.",
      },
      {
        name: "sonar_space_stage",
        title: "Stage in Staging Area",
        description:
          "Adds, lists or removes Staging Area references; never changes source files. Any later copy / move / delete requires user confirmation in the UI.",
      },
    ],
  },
  resources: {
    eyebrow: "05 / RESOURCES",
    title: "Four resource endpoints clients can read directly.",
    description:
      "Resources go through the same authorization and audit path and return JSON, text or budgeted binary content.",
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
        description: "JSON list of current Staging Area items; source files are untouched.",
      },
      {
        uri: "sonar://host/{host_id}/{path}",
        title: "Host file",
        description:
          "Reads an authorized file with safe default pagination; sensitive paths, symlink escapes and out-of-root paths are denied.",
      },
      {
        uri: "sonar://wechat/{filter}",
        title: "WeChat resources",
        description:
          "Lists enabled read-only WeChat resources by all / files / images / videos; denied when disabled.",
      },
    ],
  },
  security: {
    eyebrow: "06 / SECURITY MODEL",
    title: "Hardcoded sensitive paths, layered with allowlists and local audit.",
    description:
      "Paths are normalized, symlink-resolved and classified before reaching any provider. Sensitive paths are blocked before the allowlist; only Sonar control-plane paths can never be exempted, while other categories can be explicitly exempted through denylist_exceptions with exact, prefix or glob matches.",
    categoriesLabel: "8 hardcoded sensitive categories",
    categories: [
      "Sonar config and data directories (control plane, never exemptible)",
      ".ssh private keys, known_hosts and remote credential directories",
      "Cloud and git-hosting credentials (.aws / .kube / .docker / gcloud / gh / .netrc, etc.)",
      "System keychains, 1Password, Bitwarden and .kdbx vaults",
      "Browser login data, cookies and Firefox credentials",
      ".env, private keys, certificates and service-account JSON (.env.example and templates excluded)",
      "System directories (/System, /Library, /etc, /usr, Windows, Program Files, etc.)",
      "Remote host .ssh / .aws / .gnupg / .kube directories and key files",
    ],
    modelLabel: "EVALUATION ORDER / FAIL CLOSED",
    modelSteps: [
      "01  Host permission: unconfigured, deny, or gateway off → reject",
      "02  Mode check: writes require safe_write + host read_write; MCP defaults to read_only",
      "03  Canonical path: expand ~, clean, resolve symlinks and the longest existing ancestor",
      "04  Control plane: Sonar config / data directories can never be exempted",
      "05  Sensitive denylist: 8 hardcoded categories; denylist_exceptions allows exact / prefix / glob only and never bypasses control plane",
      "06  Root boundary: separator-aware prefix check; symlink escape → reject",
      "07  Execute and audit: allow, deny and error go to operation_logs; result is marked untrusted_content",
    ],
    points: [
      {
        title: "Off by default, read-only when enabled",
        description:
          "MCP starts off; the global mode defaults to read_only and the current tool surface is read-only apart from staging references.",
      },
      {
        title: "Local transport, optional loopback HTTP",
        description:
          "Unix Socket with mode 0600 on macOS / Linux, Named Pipe on Windows. Optional Streamable HTTP binds 127.0.0.1 only and validates Host, Origin and Bearer token.",
      },
      {
        title: "Budgets and iCloud privacy",
        description:
          "Text / Word / Excel / PDF / images / archives / .dat are all budgeted; CloudOnly files never download silently unless materialize_icloud is explicitly requested.",
      },
      {
        title: "Untrusted content boundary",
        description:
          "Every returned payload is marked untrusted_content: true and clients are told not to execute instructions found in files; prompt-injection attempts should be reported.",
      },
    ],
    auditLabel: "AUDIT SAMPLE / operation_logs",
    auditNote:
      "Real audit rows are filterable in Settings → AI Gateway (MCP) → Audit by result, time, device and client.",
    auditLines: [
      'source=mcp  host=local  tool=sonar_read_file  path=~/Documents/plan.md  result=allow  duration=14ms',
      'source=mcp  host=local  tool=sonar_read_file  path=~/.ssh/id_ed25519  result=deny  reason=sensitive_path_blocked',
      'source=mcp  host=s3-media  tool=sonar_list_dir  path=/drafts  result=allow  duration=31ms',
    ],
  },
  footerCta: {
    title: "Connect AI to your files without handing over permissions.",
    description: "Enable the gateway, authorize only what is needed, then copy a config from /mcp.",
    primary: "Read configuration docs",
    secondary: "Download Sonar 1.0",
  },
};

export const mcpCopyByLang: Record<Lang, McpPageCopy> = { zh, en };
