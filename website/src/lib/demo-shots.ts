// Generated from real MyGo app UI screenshots (cropped to focused regions).
import type { Lang } from "./assets";

export interface DemoHotspot {
  label: string;
  target: string;
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface DemoShot {
  file: string;
  hotspots: DemoHotspot[];
}

export type DemoShotsByLang = Record<Lang, Record<string, Record<string, DemoShot>>>;

export const demoShots: DemoShotsByLang = {
  "en": {
    "connect": {
      "local": {
        "file": "/demos/en/connect-local.jpg",
        "hotspots": [
          {
            "label": "Home",
            "target": "local",
            "x": 5.0625,
            "y": 5.2783,
            "w": 7.6504,
            "h": 5.0876
          },
          {
            "label": "Ubuntu Server",
            "target": "ssh",
            "x": 5.0625,
            "y": 78.3115,
            "w": 26.2812,
            "h": 5.0876
          },
          {
            "label": "Photos",
            "target": "s3",
            "x": 13.1504,
            "y": 29.5727,
            "w": 7.9169,
            "h": 4.4988
          },
          {
            "label": "NAS",
            "target": "nas",
            "x": 5.0625,
            "y": 94.3115,
            "w": 26.2812,
            "h": 5.0876
          }
        ]
      },
      "nas": {
        "file": "/demos/en/connect-nas.jpg",
        "hotspots": [
          {
            "label": "Home",
            "target": "local",
            "x": 5.0625,
            "y": 5.2783,
            "w": 7.6504,
            "h": 5.0876
          },
          {
            "label": "Ubuntu Server",
            "target": "ssh",
            "x": 5.0625,
            "y": 78.3115,
            "w": 26.2812,
            "h": 5.0876
          },
          {
            "label": "Photos",
            "target": "s3",
            "x": 13.1504,
            "y": 29.5727,
            "w": 7.9169,
            "h": 4.4988
          },
          {
            "label": "NAS",
            "target": "nas",
            "x": 5.0625,
            "y": 94.3115,
            "w": 26.2812,
            "h": 5.0876
          }
        ]
      },
      "s3": {
        "file": "/demos/en/connect-s3.jpg",
        "hotspots": [
          {
            "label": "Home",
            "target": "local",
            "x": 5.0625,
            "y": 5.2783,
            "w": 7.6504,
            "h": 5.0876
          },
          {
            "label": "Ubuntu Server",
            "target": "ssh",
            "x": 5.0625,
            "y": 78.3115,
            "w": 26.2812,
            "h": 5.0876
          },
          {
            "label": "Photos",
            "target": "s3",
            "x": 13.1504,
            "y": 29.5727,
            "w": 7.9169,
            "h": 4.4988
          },
          {
            "label": "NAS",
            "target": "nas",
            "x": 5.0625,
            "y": 94.3115,
            "w": 26.2812,
            "h": 5.0876
          }
        ]
      },
      "ssh": {
        "file": "/demos/en/connect-ssh.jpg",
        "hotspots": [
          {
            "label": "Home",
            "target": "local",
            "x": 5.0625,
            "y": 5.2783,
            "w": 7.6504,
            "h": 5.0876
          },
          {
            "label": "Ubuntu Server",
            "target": "ssh",
            "x": 5.0625,
            "y": 78.3115,
            "w": 26.2812,
            "h": 5.0876
          },
          {
            "label": "Photos",
            "target": "s3",
            "x": 13.1504,
            "y": 29.5727,
            "w": 7.9169,
            "h": 4.4988
          },
          {
            "label": "NAS",
            "target": "nas",
            "x": 5.0625,
            "y": 94.3115,
            "w": 26.2812,
            "h": 5.0876
          }
        ]
      }
    },
    "hero": {
      "edit": {
        "file": "/demos/en/hero-edit.jpg",
        "hotspots": [
          {
            "label": "Preview",
            "target": "preview",
            "x": 57.9848,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          },
          {
            "label": "Source",
            "target": "source",
            "x": 61.7727,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          }
        ]
      },
      "preview": {
        "file": "/demos/en/hero-preview.jpg",
        "hotspots": [
          {
            "label": "WYSIWYG",
            "target": "edit",
            "x": 59.8788,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          },
          {
            "label": "Source",
            "target": "source",
            "x": 61.7727,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          }
        ]
      },
      "source": {
        "file": "/demos/en/hero-source.jpg",
        "hotspots": [
          {
            "label": "Preview",
            "target": "preview",
            "x": 57.9848,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          },
          {
            "label": "WYSIWYG",
            "target": "edit",
            "x": 59.8788,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          }
        ]
      }
    },
    "history": {
      "drawer": {
        "file": "/demos/en/history-drawer.jpg",
        "hotspots": [
          {
            "label": "Close details",
            "target": "list",
            "x": 94.4043,
            "y": 2.9779,
            "w": 4.383,
            "h": 5.6286
          }
        ]
      },
      "list": {
        "file": "/demos/en/history-list.jpg",
        "hotspots": [
          {
            "label": "poster.jpg",
            "target": "drawer",
            "x": 16.3191,
            "y": 45.7959,
            "w": 8.5263,
            "h": 3.4669
          }
        ]
      }
    },
    "mcp": {
      "audit": {
        "file": "/demos/en/mcp-audit.jpg",
        "hotspots": [
          {
            "label": "Gateway",
            "target": "gateway",
            "x": 17.9804,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "Permissions",
            "target": "permissions",
            "x": 37.0245,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "AI Clients",
            "target": "clients",
            "x": 56.0686,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          }
        ]
      },
      "clients": {
        "file": "/demos/en/mcp-clients.jpg",
        "hotspots": [
          {
            "label": "Gateway",
            "target": "gateway",
            "x": 17.9804,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "Permissions",
            "target": "permissions",
            "x": 37.0245,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "Audit",
            "target": "audit",
            "x": 75.1127,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          }
        ]
      },
      "gateway": {
        "file": "/demos/en/mcp-gateway.jpg",
        "hotspots": [
          {
            "label": "Permissions",
            "target": "permissions",
            "x": 37.0245,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "AI Clients",
            "target": "clients",
            "x": 56.0686,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "Audit",
            "target": "audit",
            "x": 75.1127,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          }
        ]
      },
      "permissions": {
        "file": "/demos/en/mcp-permissions.jpg",
        "hotspots": [
          {
            "label": "Gateway",
            "target": "gateway",
            "x": 17.9804,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "AI Clients",
            "target": "clients",
            "x": 56.0686,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "Audit",
            "target": "audit",
            "x": 75.1127,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          }
        ]
      }
    },
    "mount": {
      "off": {
        "file": "/demos/en/mount-off.jpg",
        "hotspots": [
          {
            "label": "Enable Disk Mounting",
            "target": "on",
            "x": 89.9667,
            "y": 23.1308,
            "w": 6.019,
            "h": 5.7905
          }
        ]
      },
      "on": {
        "file": "/demos/en/mount-on.jpg",
        "hotspots": [
          {
            "label": "Enable Disk Mounting",
            "target": "off",
            "x": 89.9667,
            "y": 23.1308,
            "w": 6.019,
            "h": 5.7905
          }
        ]
      }
    },
    "preview": {
      "code": {
        "file": "/demos/en/preview-code.jpg",
        "hotspots": [
          {
            "label": "launch-notes.md",
            "target": "md",
            "x": 5.0364,
            "y": 27.0579,
            "w": 10.5478,
            "h": 2.9579
          },
          {
            "label": "annual-report.pdf",
            "target": "pdf",
            "x": 5.0364,
            "y": 13.1044,
            "w": 10.9558,
            "h": 2.9579
          },
          {
            "label": "budget.xlsx",
            "target": "excel",
            "x": 5.0364,
            "y": 17.7555,
            "w": 7.5863,
            "h": 2.9579
          },
          {
            "label": "poster.jpg",
            "target": "image",
            "x": 5.4909,
            "y": 31.709,
            "w": 7.116,
            "h": 2.9579
          }
        ]
      },
      "excel": {
        "file": "/demos/en/preview-excel.jpg",
        "hotspots": [
          {
            "label": "launch-notes.md",
            "target": "md",
            "x": 5.0364,
            "y": 27.0579,
            "w": 10.5478,
            "h": 2.9579
          },
          {
            "label": "gateway.go",
            "target": "code",
            "x": 5.0364,
            "y": 22.4067,
            "w": 7.4271,
            "h": 2.9579
          },
          {
            "label": "annual-report.pdf",
            "target": "pdf",
            "x": 5.0364,
            "y": 13.1044,
            "w": 10.9558,
            "h": 2.9579
          },
          {
            "label": "poster.jpg",
            "target": "image",
            "x": 5.4909,
            "y": 31.709,
            "w": 7.116,
            "h": 2.9579
          }
        ]
      },
      "image": {
        "file": "/demos/en/preview-image.jpg",
        "hotspots": [
          {
            "label": "launch-notes.md",
            "target": "md",
            "x": 5.0364,
            "y": 27.0579,
            "w": 10.5478,
            "h": 2.9579
          },
          {
            "label": "gateway.go",
            "target": "code",
            "x": 5.0364,
            "y": 22.4067,
            "w": 7.4271,
            "h": 2.9579
          },
          {
            "label": "annual-report.pdf",
            "target": "pdf",
            "x": 5.0364,
            "y": 13.1044,
            "w": 10.9558,
            "h": 2.9579
          },
          {
            "label": "budget.xlsx",
            "target": "excel",
            "x": 5.0364,
            "y": 17.7555,
            "w": 7.5863,
            "h": 2.9579
          }
        ]
      },
      "md": {
        "file": "/demos/en/preview-md.jpg",
        "hotspots": [
          {
            "label": "gateway.go",
            "target": "code",
            "x": 5.0364,
            "y": 22.4067,
            "w": 7.4271,
            "h": 2.9579
          },
          {
            "label": "annual-report.pdf",
            "target": "pdf",
            "x": 5.0364,
            "y": 13.1044,
            "w": 10.9558,
            "h": 2.9579
          },
          {
            "label": "budget.xlsx",
            "target": "excel",
            "x": 5.0364,
            "y": 17.7555,
            "w": 7.5863,
            "h": 2.9579
          },
          {
            "label": "poster.jpg",
            "target": "image",
            "x": 5.4909,
            "y": 31.709,
            "w": 7.116,
            "h": 2.9579
          }
        ]
      },
      "pdf": {
        "file": "/demos/en/preview-pdf.jpg",
        "hotspots": [
          {
            "label": "launch-notes.md",
            "target": "md",
            "x": 5.0364,
            "y": 27.0579,
            "w": 10.5478,
            "h": 2.9579
          },
          {
            "label": "gateway.go",
            "target": "code",
            "x": 5.0364,
            "y": 22.4067,
            "w": 7.4271,
            "h": 2.9579
          },
          {
            "label": "budget.xlsx",
            "target": "excel",
            "x": 5.0364,
            "y": 17.7555,
            "w": 7.5863,
            "h": 2.9579
          },
          {
            "label": "poster.jpg",
            "target": "image",
            "x": 5.4909,
            "y": 31.709,
            "w": 7.116,
            "h": 2.9579
          }
        ]
      }
    },
    "quickjump": {
      "content": {
        "file": "/demos/en/quickjump-content.jpg",
        "hotspots": [
          {
            "label": "/ Dirs",
            "target": "dirs",
            "x": 52.2828,
            "y": 19.3903,
            "w": 5.2865,
            "h": 3.6951
          }
        ]
      },
      "dirs": {
        "file": "/demos/en/quickjump-dirs.jpg",
        "hotspots": [
          {
            "label": "? Content",
            "target": "content",
            "x": 66.3222,
            "y": 19.3903,
            "w": 8.347,
            "h": 3.6951
          }
        ]
      },
      "files": {
        "file": "/demos/en/quickjump-files.jpg",
        "hotspots": [
          {
            "label": "/ Dirs",
            "target": "dirs",
            "x": 52.2828,
            "y": 19.3903,
            "w": 5.2865,
            "h": 3.6951
          },
          {
            "label": "? Content",
            "target": "content",
            "x": 66.3222,
            "y": 19.3903,
            "w": 8.347,
            "h": 3.6951
          }
        ]
      }
    },
    "devmode": {
      "changes": {
        "file": "/demos/en/devmode-changes.jpg",
        "hotspots": []
      },
      "sidebar": {
        "file": "/demos/en/devmode-sidebar.jpg",
        "hotspots": [
          {
            "label": "Changes",
            "target": "changes",
            "x": 3.125,
            "y": 5.9534,
            "w": 7.8578,
            "h": 4.4266
          }
        ]
      }
    },
    "split": {
      "split": {
        "file": "/demos/en/split-split.jpg",
        "hotspots": []
      },
      "tabs": {
        "file": "/demos/en/split-tabs.jpg",
        "hotspots": []
      }
    },
    "staging": {
      "items": {
        "file": "/demos/en/staging-items.jpg",
        "hotspots": [
          {
            "label": "Select All",
            "target": "selected",
            "x": 78.8741,
            "y": 88.9474,
            "w": 6.7954,
            "h": 4.2105
          }
        ]
      },
      "selected": {
        "file": "/demos/en/staging-selected.jpg",
        "hotspots": [
          {
            "label": "Deselect All",
            "target": "items",
            "x": 77.7296,
            "y": 88.9474,
            "w": 7.94,
            "h": 4.2105
          }
        ]
      }
    }
  },
  "zh": {
    "connect": {
      "local": {
        "file": "/demos/zh/connect-local.jpg",
        "hotspots": [
          {
            "label": "主目录",
            "target": "local",
            "x": 5.0625,
            "y": 5.2783,
            "w": 8.1088,
            "h": 5.0876
          },
          {
            "label": "Ubuntu Server",
            "target": "ssh",
            "x": 5.0625,
            "y": 78.3115,
            "w": 26.2812,
            "h": 5.0876
          },
          {
            "label": "摄影素材",
            "target": "s3",
            "x": 13.6088,
            "y": 29.5727,
            "w": 8.8974,
            "h": 4.4988
          },
          {
            "label": "NAS",
            "target": "nas",
            "x": 5.0625,
            "y": 94.3115,
            "w": 26.2812,
            "h": 5.0876
          }
        ]
      },
      "nas": {
        "file": "/demos/zh/connect-nas.jpg",
        "hotspots": [
          {
            "label": "主目录",
            "target": "local",
            "x": 5.0625,
            "y": 5.2783,
            "w": 8.1088,
            "h": 5.0876
          },
          {
            "label": "Ubuntu Server",
            "target": "ssh",
            "x": 5.0625,
            "y": 78.3115,
            "w": 26.2812,
            "h": 5.0876
          },
          {
            "label": "摄影素材",
            "target": "s3",
            "x": 13.6088,
            "y": 29.5727,
            "w": 8.8974,
            "h": 4.4988
          },
          {
            "label": "NAS",
            "target": "nas",
            "x": 5.0625,
            "y": 94.3115,
            "w": 26.2812,
            "h": 5.0876
          }
        ]
      },
      "s3": {
        "file": "/demos/zh/connect-s3.jpg",
        "hotspots": [
          {
            "label": "主目录",
            "target": "local",
            "x": 5.0625,
            "y": 5.2783,
            "w": 8.1088,
            "h": 5.0876
          },
          {
            "label": "Ubuntu Server",
            "target": "ssh",
            "x": 5.0625,
            "y": 78.3115,
            "w": 26.2812,
            "h": 5.0876
          },
          {
            "label": "摄影素材",
            "target": "s3",
            "x": 13.6088,
            "y": 29.5727,
            "w": 8.8974,
            "h": 4.4988
          },
          {
            "label": "NAS",
            "target": "nas",
            "x": 5.0625,
            "y": 94.3115,
            "w": 26.2812,
            "h": 5.0876
          }
        ]
      },
      "ssh": {
        "file": "/demos/zh/connect-ssh.jpg",
        "hotspots": [
          {
            "label": "主目录",
            "target": "local",
            "x": 5.0625,
            "y": 5.2783,
            "w": 8.1088,
            "h": 5.0876
          },
          {
            "label": "Ubuntu Server",
            "target": "ssh",
            "x": 5.0625,
            "y": 78.3115,
            "w": 26.2812,
            "h": 5.0876
          },
          {
            "label": "摄影素材",
            "target": "s3",
            "x": 13.6088,
            "y": 29.5727,
            "w": 8.8974,
            "h": 4.4988
          },
          {
            "label": "NAS",
            "target": "nas",
            "x": 5.0625,
            "y": 94.3115,
            "w": 26.2812,
            "h": 5.0876
          }
        ]
      }
    },
    "hero": {
      "edit": {
        "file": "/demos/zh/hero-edit.jpg",
        "hotspots": [
          {
            "label": "预览",
            "target": "preview",
            "x": 57.9848,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          },
          {
            "label": "源码",
            "target": "source",
            "x": 61.7727,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          }
        ]
      },
      "preview": {
        "file": "/demos/zh/hero-preview.jpg",
        "hotspots": [
          {
            "label": "所见即所得",
            "target": "edit",
            "x": 59.8788,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          },
          {
            "label": "源码",
            "target": "source",
            "x": 61.7727,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          }
        ]
      },
      "source": {
        "file": "/demos/zh/hero-source.jpg",
        "hotspots": [
          {
            "label": "预览",
            "target": "preview",
            "x": 57.9848,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          },
          {
            "label": "所见即所得",
            "target": "edit",
            "x": 59.8788,
            "y": 12.2804,
            "w": 2.8182,
            "h": 3.52
          }
        ]
      }
    },
    "history": {
      "drawer": {
        "file": "/demos/zh/history-drawer.jpg",
        "hotspots": [
          {
            "label": "关闭详情",
            "target": "list",
            "x": 94.4043,
            "y": 2.9779,
            "w": 4.383,
            "h": 5.6286
          }
        ]
      },
      "list": {
        "file": "/demos/zh/history-list.jpg",
        "hotspots": [
          {
            "label": "海报.jpg",
            "target": "drawer",
            "x": 16.3191,
            "y": 45.7959,
            "w": 7.1054,
            "h": 3.4669
          }
        ]
      }
    },
    "mcp": {
      "audit": {
        "file": "/demos/zh/mcp-audit.jpg",
        "hotspots": [
          {
            "label": "网关",
            "target": "gateway",
            "x": 17.9804,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "权限",
            "target": "permissions",
            "x": 37.0245,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "AI 客户端",
            "target": "clients",
            "x": 56.0686,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          }
        ]
      },
      "clients": {
        "file": "/demos/zh/mcp-clients.jpg",
        "hotspots": [
          {
            "label": "网关",
            "target": "gateway",
            "x": 17.9804,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "权限",
            "target": "permissions",
            "x": 37.0245,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "审计",
            "target": "audit",
            "x": 75.1127,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          }
        ]
      },
      "gateway": {
        "file": "/demos/zh/mcp-gateway.jpg",
        "hotspots": [
          {
            "label": "权限",
            "target": "permissions",
            "x": 37.0245,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "AI 客户端",
            "target": "clients",
            "x": 56.0686,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "审计",
            "target": "audit",
            "x": 75.1127,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          }
        ]
      },
      "permissions": {
        "file": "/demos/zh/mcp-permissions.jpg",
        "hotspots": [
          {
            "label": "网关",
            "target": "gateway",
            "x": 17.9804,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "AI 客户端",
            "target": "clients",
            "x": 56.0686,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          },
          {
            "label": "审计",
            "target": "audit",
            "x": 75.1127,
            "y": 14.5392,
            "w": 19.9461,
            "h": 5.8056
          }
        ]
      }
    },
    "mount": {
      "off": {
        "file": "/demos/zh/mount-off.jpg",
        "hotspots": [
          {
            "label": "启用磁盘挂载",
            "target": "on",
            "x": 89.9667,
            "y": 23.1308,
            "w": 6.019,
            "h": 5.7905
          }
        ]
      },
      "on": {
        "file": "/demos/zh/mount-on.jpg",
        "hotspots": [
          {
            "label": "启用磁盘挂载",
            "target": "off",
            "x": 89.9667,
            "y": 23.1308,
            "w": 6.019,
            "h": 5.7905
          }
        ]
      }
    },
    "preview": {
      "code": {
        "file": "/demos/zh/preview-code.jpg",
        "hotspots": [
          {
            "label": "产品发布.md",
            "target": "md",
            "x": 5.0364,
            "y": 13.1044,
            "w": 7.9748,
            "h": 2.9579
          },
          {
            "label": "年度报告.pdf",
            "target": "pdf",
            "x": 5.0364,
            "y": 17.7555,
            "w": 8.0885,
            "h": 2.9579
          },
          {
            "label": "预算表.xlsx",
            "target": "excel",
            "x": 5.0364,
            "y": 36.3602,
            "w": 7.1796,
            "h": 2.9579
          },
          {
            "label": "海报.jpg",
            "target": "image",
            "x": 5.4909,
            "y": 22.4067,
            "w": 5.9995,
            "h": 2.9579
          }
        ]
      },
      "excel": {
        "file": "/demos/zh/preview-excel.jpg",
        "hotspots": [
          {
            "label": "产品发布.md",
            "target": "md",
            "x": 5.0364,
            "y": 13.1044,
            "w": 7.9748,
            "h": 2.9579
          },
          {
            "label": "网关示例.go",
            "target": "code",
            "x": 5.0364,
            "y": 31.709,
            "w": 7.6159,
            "h": 2.9579
          },
          {
            "label": "年度报告.pdf",
            "target": "pdf",
            "x": 5.0364,
            "y": 17.7555,
            "w": 8.0885,
            "h": 2.9579
          },
          {
            "label": "海报.jpg",
            "target": "image",
            "x": 5.4909,
            "y": 22.4067,
            "w": 5.9995,
            "h": 2.9579
          }
        ]
      },
      "image": {
        "file": "/demos/zh/preview-image.jpg",
        "hotspots": [
          {
            "label": "产品发布.md",
            "target": "md",
            "x": 5.0364,
            "y": 13.1044,
            "w": 7.9748,
            "h": 2.9579
          },
          {
            "label": "网关示例.go",
            "target": "code",
            "x": 5.0364,
            "y": 31.709,
            "w": 7.6159,
            "h": 2.9579
          },
          {
            "label": "年度报告.pdf",
            "target": "pdf",
            "x": 5.0364,
            "y": 17.7555,
            "w": 8.0885,
            "h": 2.9579
          },
          {
            "label": "预算表.xlsx",
            "target": "excel",
            "x": 5.0364,
            "y": 36.3602,
            "w": 7.1796,
            "h": 2.9579
          }
        ]
      },
      "md": {
        "file": "/demos/zh/preview-md.jpg",
        "hotspots": [
          {
            "label": "网关示例.go",
            "target": "code",
            "x": 5.0364,
            "y": 31.709,
            "w": 7.6159,
            "h": 2.9579
          },
          {
            "label": "年度报告.pdf",
            "target": "pdf",
            "x": 5.0364,
            "y": 17.7555,
            "w": 8.0885,
            "h": 2.9579
          },
          {
            "label": "预算表.xlsx",
            "target": "excel",
            "x": 5.0364,
            "y": 36.3602,
            "w": 7.1796,
            "h": 2.9579
          },
          {
            "label": "海报.jpg",
            "target": "image",
            "x": 5.4909,
            "y": 22.4067,
            "w": 5.9995,
            "h": 2.9579
          }
        ]
      },
      "pdf": {
        "file": "/demos/zh/preview-pdf.jpg",
        "hotspots": [
          {
            "label": "产品发布.md",
            "target": "md",
            "x": 5.0364,
            "y": 13.1044,
            "w": 7.9748,
            "h": 2.9579
          },
          {
            "label": "网关示例.go",
            "target": "code",
            "x": 5.0364,
            "y": 31.709,
            "w": 7.6159,
            "h": 2.9579
          },
          {
            "label": "预算表.xlsx",
            "target": "excel",
            "x": 5.0364,
            "y": 36.3602,
            "w": 7.1796,
            "h": 2.9579
          },
          {
            "label": "海报.jpg",
            "target": "image",
            "x": 5.4909,
            "y": 22.4067,
            "w": 5.9995,
            "h": 2.9579
          }
        ]
      }
    },
    "quickjump": {
      "content": {
        "file": "/demos/zh/quickjump-content.jpg",
        "hotspots": [
          {
            "label": "/ 目录",
            "target": "dirs",
            "x": 59.9724,
            "y": 19.3903,
            "w": 5.3425,
            "h": 3.6951
          }
        ]
      },
      "dirs": {
        "file": "/demos/zh/quickjump-dirs.jpg",
        "hotspots": [
          {
            "label": "? 内容",
            "target": "content",
            "x": 73.6348,
            "y": 19.3903,
            "w": 5.6434,
            "h": 3.6951
          }
        ]
      },
      "files": {
        "file": "/demos/zh/quickjump-files.jpg",
        "hotspots": [
          {
            "label": "/ 目录",
            "target": "dirs",
            "x": 59.9724,
            "y": 19.3903,
            "w": 5.3425,
            "h": 3.6951
          },
          {
            "label": "? 内容",
            "target": "content",
            "x": 73.6348,
            "y": 19.3903,
            "w": 5.6434,
            "h": 3.6951
          }
        ]
      }
    },
    "devmode": {
      "changes": {
        "file": "/demos/zh/devmode-changes.jpg",
        "hotspots": []
      },
      "sidebar": {
        "file": "/demos/zh/devmode-sidebar.jpg",
        "hotspots": [
          {
            "label": "变更",
            "target": "changes",
            "x": 3.125,
            "y": 5.9534,
            "w": 4.4796,
            "h": 4.4266
          }
        ]
      }
    },
    "split": {
      "split": {
        "file": "/demos/zh/split-split.jpg",
        "hotspots": []
      },
      "tabs": {
        "file": "/demos/zh/split-tabs.jpg",
        "hotspots": []
      }
    },
    "staging": {
      "items": {
        "file": "/demos/zh/staging-items.jpg",
        "hotspots": [
          {
            "label": "全选",
            "target": "selected",
            "x": 85.2489,
            "y": 88.9474,
            "w": 4.3457,
            "h": 4.2105
          }
        ]
      },
      "selected": {
        "file": "/demos/zh/staging-selected.jpg",
        "hotspots": [
          {
            "label": "取消全选",
            "target": "items",
            "x": 83.3703,
            "y": 88.9474,
            "w": 6.2242,
            "h": 4.2105
          }
        ]
      }
    }
  }
} as const;
