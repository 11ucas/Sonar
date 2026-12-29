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
    }
  },
  "zh": {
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
    }
  }
} as const;
