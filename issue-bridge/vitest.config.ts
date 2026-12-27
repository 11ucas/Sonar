import { cloudflareTest } from "@cloudflare/vitest-plugin";
import { defineConfig } from "vitest/config";

const TEST_PRIVATE_KEY = `-----BEGIN PRIVATE KEY-----
MIIEvAIBADANBgkqhkiG9w0BAQEFAASCBKYwggSiAgEAAoIBAQCtC3YBAzMvxuoJ
PLAVZaNCvoV8GqusZbebMWlxkYxW0a4a3P2MyuY8KW3O5SeqGpBqdji64yelDf98
AVxknEB2HpaOmEdbdWD5Sc1poeDJeJwZlBOrGOMMw58jEkjngebyA4uFajMsDn0k
psfCTwFRGT/DKebz/fn4ltpxzWeOIvm2pzWKy1VYbKwqa1RFScXTq2Y6M+puGDJ8
Oa4tq1ad5ZqMiHYjb1PqcnUw6qHBUoCMW/QyaBZwkQTDWj4THtlIbFJD2xbijqB3
WNPIghkhW65Htkd71htJGajfqPMujHi33QAzjliFeWLFySCCHBMg6SL2vpzthfv7
v/BhijbxAgMBAAECggEABZRGBLhWsSanqw6S2s3BGsjLwvmVKWTKK63HKYs4zB/M
jj8ryZtNGwl26eHHipt6poQTRitGvvKZlyTwFqpXBbfswMI2IsPBEaiIf+xhM/24
gracf7q4r1OrUNUpFpXAnXLxz6Zh6fy5mjHqZOBpOXUn8iHquVkp8xLiDiNCQHng
ig0+7c30+iZqd9NxHyJN42FhH2lZpvSjyI8WLndA9AhXOHvMD8WnEjw/yHOHcOCb
ewPp43thRUmL/6MSAp31ZgmG4+1Tg4ezR8AMjiBqa0ynWWDQZ2qvhHYcXJXtVAmI
Qxuw1DacTV0j5HnxP8zSwWm/UdIVWMd+1MNZgchD8QKBgQDtHldLtrCvIMspIczZ
ruXppemSBEiifL2DP4yjvIM/FhY1KdIBLnuj5/nB2KtvE2Y6KxaTPVR5LADj0GIw
s5+fFT3LVq/AAB9FOc4RvmFfjSqqTz08XHkdQYgj4WPyLHWbXScA/QLdcS5EYr7d
AZMkdPaoiclUQP9mejZIm40mhQKBgQC60vojXvYWRcImFCPBZKo/kFg+AQnN5yRR
UWi9ryKW1FgmKgKY3u+1WqIiHc/9r337EULYnDzWQDk54nvKSop+KxLKmNHAq4ak
Hvibu76GAF+z4ikbklQI6mpJbAAyzp2Nb44lBmSmF6HVnowNvZaONC9zknegSROn
xOC7oHVIfQKBgBdXHDqssfmbHcRful1XFPSJy1L/LvMnmjP4JmzbmoO0Nd1nz28k
VzFMHU6SeFWHsFFbem5l5BHFXhUOpwuqMrUjDyEb2FLq8CkNRpaCie0w5Rk8kYeG
hrl1gOQfRIpLDAyN/8/eF9EaWfaLTcRNamF1Te5LGdE8UKeSshM1lJBNAoGAUNPq
iNcS3Pv9TYA1H/yvc6S9qMXGOiEgo1X3XOmiq2LfaFOQoBcD2pCFyQDg9b6xYKhN
JW4jHAbZO2PzbsflN0TncmO/i/4p2GPV53rIqS0MOsVER7t9RAY3SeDCDTk7DPAQ
rZAgh4N97vATY/Z8ZrXJOdVKkDxNlq4lFMgNNfkCgYBVzqj439P27PNx3cI4zOGU
KsS2SsXtPzpbuNHtDUKUDtelZ78zLxmo/j9Lmu6hKkM8Tp3RDkJHBihNGgpA5Zx4
d6gpOhi2ay6bU5DoWfDmYFWWwzr5elDjtxOHZdVbK7Ot2naIWLvht/pGBtwm7ct0
UyYD6IjHPhAXT14IwfItpQ==
-----END PRIVATE KEY-----`;

export default defineConfig({
  plugins: [
    cloudflareTest({
      wrangler: {
        configPath: "./wrangler.jsonc",
      },
      miniflare: {
        bindings: {
          GITHUB_APP_ID: "123456",
          GITHUB_APP_PRIVATE_KEY: TEST_PRIVATE_KEY,
          GITHUB_APP_SLUG: "sonar-agent",
          GITHUB_WEBHOOK_SECRET: "test-webhook-secret",
          SELF_LOGIN: "11ucas",
          TELEGRAM_BOT_TOKEN: "123:test-token",
          TELEGRAM_WEBHOOK_SECRET: "test-telegram-secret",
          TELEGRAM_CHAT_ID: "42",
          TELEGRAM_ALLOWED_USER_IDS: "42,99",
        },
      },
    }),
  ],
  test: {
    include: ["test/**/*.test.ts"],
  },
});