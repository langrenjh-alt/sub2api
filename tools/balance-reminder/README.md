# 大户余额提醒（Windows）

本机运行 BalanceReminder.exe，管理员在“大户余额提醒”添加用户和阈值。程序关闭窗口会缩到系统托盘；通过托盘菜单退出。无需管理员密码。测试按钮只触发测试弹窗和系统提示音。

**SSE（推荐）**：点击“配对提醒客户端”，把地址与令牌粘贴到客户端并保存。只需出站 HTTPS，断线后每 5 秒重连，从持久化的事件编号继续。重新配对使旧令牌失效。配置用 Windows DPAPI CurrentUser 保存，只能由当前 Windows 用户解密。

**Webhook**：开启本机接收并设置密钥；在服务端规则填相同密钥，以及能到达此电脑的公网 HTTPS 反向代理地址（转发至 http://127.0.0.1:18771/balance-alert/）。不要直接填本机回环地址。桌面端验证原始请求体的 HMAC-SHA256 签名，并按事件 ID 去重。没有 HTTPS 入口时只选 SSE 即可。系统静音或禁用系统提示音会影响声音。

**口径**：毛利润 = 所选使用记录的实际消费合计 − 账户成本合计；毛利率 = 毛利润 / 实际消费合计 × 100%。实际消费为零时毛利率显示 —。这是使用记录毛利，不含支付手续费等经营开支。

**通知语义**：共享数据库每 20 秒采样。首次检查已低于阈值也产生提醒，恢复后重新武装。短于采样间隔且在两次采样之间已恢复的低值可能不被捕获。Webhook 是至少一次投递，HTTP 2xx 视为成功；接收方应以事件 id 为幂等键。历史保留 90 天。默认不监控任何用户。

编译（Windows .NET Framework）：在源码根目录运行 PowerShell：

```powershell
& "$env:WINDIR\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /nologo /target:winexe /optimize+ /codepage:65001 /out:BalanceReminder.exe /r:System.Windows.Forms.dll /r:System.Drawing.dll /r:System.Security.dll /r:System.Web.Extensions.dll .\tools\balance-reminder\BalanceReminder.cs
```
