# 对象存储实网测试

对象存储 Provider 的实网验收使用临时前缀写入并清理测试对象。仅对专用测试桶运行：

```bash
go test -v ./internal/provider/s3 -run '^TestLiveS3$'
```

支持通过以下前缀环境变量开启对应云厂商的实网测试；未设置 `BUCKET` 的用例会自动跳过：

- `SONAR_S3_TEST_AWS_`：`BUCKET`、`REGION`，可选 `PROFILE` / `ACCESS_KEY` / `SECRET_KEY` / `SESSION_TOKEN`
- `SONAR_S3_TEST_R2_`：`BUCKET`、`ENDPOINT`，以及同前缀的 `ACCESS_KEY` / `SECRET_KEY` / `SESSION_TOKEN`
- `SONAR_S3_TEST_ALIYUN_OSS_`、`SONAR_S3_TEST_TENCENT_COS_`、`SONAR_S3_TEST_QINIU_KODO_`、`SONAR_S3_TEST_VOLCENGINE_TOS_`：`BUCKET`、`REGION`、`ACCESS_KEY`、`SECRET_KEY`，可选 `ENDPOINT` / `SESSION_TOKEN` / `PATH_STYLE` / `CONDITIONAL`

阿里云 OSS、腾讯云 COS、火山引擎 TOS、七牛云 Kodo 的专用测试桶与设备连接信息保存在 1Password 的 `Sonar` 保险库中。运行实网测试或添加测试设备时，请按 [AGENTS.md](../AGENTS.md) 的约定通过 `op` CLI 读取对应条目，不要把密钥写入仓库、脚本、环境文件或测试报告。
