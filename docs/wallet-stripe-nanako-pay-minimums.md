# 钱包充值：Stripe 与 Nanako Pay 的独立最低金额

Stripe 和 Nanako Pay 的最低额原本就能分别保存；问题在钱包，不在配置存储。普通模式下，将 Stripe 设为 50、Nanako Pay 设为 10，旧钱包会在输入 10 时同时禁用两个按钮。修复后，10–49 只能选 Nanako Pay；达到 50 才能同时选择两者。这里的数值指**充值本金的基础单位**，不是加手续费后的实付金额。

## 如何分别设置

在系统设置的「支付网关」中，打开对应页签，填写并保存。现有有效配置升级后无需重填。

| 页签和字段 | 保存键 | 钱包信息字段 | 有效配置 |
| --- | --- | --- | --- |
| Stripe → 最低充值（美元） | `StripeMinTopUp` | `stripe_min_topup` | 非负整数。设为 0 表示不另加配置下限，并不允许零金额订单。 |
| Nanako Pay → 最低充值 | `NanakoPayMinTopUp` | `nanako_pay_min_topup` | 至少为 1 的整数。改变收款币种不会改变这个本金门槛。 |

只改其中一项后，刷新钱包，通过 `GET /api/user/topup/info` 即可核对两个值。不要改「常规」页签中的易支付 `MinTopUp`。目前服务端按整数读取配置；即使 Stripe 表单允许输入小数，也不要将 `1.5` 之类的值当成有效门槛。本次未改变配置的数据类型或保存规则。

## 根因与修复

- [后台表单](../web/src/features/system-settings/integrations/payment-settings-section.tsx)和[钱包信息接口](../controller/topup.go)读写的是两个不同的键。[Stripe](../controller/topup_stripe.go) 和 [Nanako Pay](../controller/topup_nanako_pay.go) 的报价与下单也各自校验下限，不需要新增配置、修改订单表或放宽服务端限制。
- 旧钱包取第一个启用渠道的下限，又把它套在输入框、默认快捷金额、所有按钮及点击检查上。若自定义支付方式行缺失下限，某些金额反而会错误放行。现在[金额规则](../web/src/features/wallet/lib/topup-amount.ts)优先使用对应渠道的顶层配置；[充值卡](../web/src/features/wallet/components/recharge-form-card.tsx)和[下单入口](../web/src/features/wallet/index.tsx)共用同一判断。输入提示和未配置时的快捷首档取可达渠道中最低的门槛，后台已有的档位和折扣保留。
- Stripe GBP 使用整数人民币本金 `amount_cny`；切到 Nanako 时按站内 CNY/USD 汇率换算为可提交的整数 `amount`，不向上补到最低额。普通 `TOKENS` 请求传原始额度。支付币种汇率、手续费和赠送余额不参与这两个配置下限的比较。
- [报价与确认](../web/src/features/wallet/hooks/use-payment.ts)绑定所选渠道和提交金额。Nanako 报价失败会显示错误，不会打开零金额确认框；改金额或切渠道后返回的旧报价会被丢弃。普通 Stripe 由 Checkout 定价，无需本地预报价；GBP 必须有与人民币本金匹配的有效报价和 `quote_id`。

## 验收用例

下表的「可选」仅表示通过本地金额检查，最终以服务端报价和订单校验为准。

| 配置或操作 | 预期结果 |
| --- | --- |
| 普通模式，Stripe 50 / Nanako 10 | 输入 9 两者不可选；10 或 49 仅 Nanako；50 两者可选。无自定义档位时，首档为 10。 |
| 反向配置：Stripe 10 / Nanako 50 | 输入 10 或 20 仅 Stripe 可选。交换列表顺序、改显示名称或保留过时的行下限，都不改变结果。 |
| 只开 Nanako，Stripe 旧行或 GBP 标记仍在 | 输入按 Nanako 的单位和门槛判断；禁用的 Stripe 不影响输入或可用渠道。 |
| GBP 模式，50 / 10，1 USD = 7.3 CNY | 输入 72 CNY 两者不可选；73、364 仅 Nanako；365 两者可选。73 选 Nanako，报价和下单都发 `amount: 10`；从普通输入 50 切回 Stripe 发 `amount_cny: 365`，重新报价。 |
| `TOKENS` 展示，每个基础单位为 500,000 额度 | Nanako 最低 10 时，4,999,999 不足，5,000,000 可选。普通 Stripe 仍受原始 `amount` 上限 10,000 约束，不会为了可选而放宽上限。 |
| 报价失败、切换或重复输入 | Nanako 报价失败不下单；迟到报价和不匹配的 GBP 报价不能用于确认。 |

![测试环境的钱包：输入 73 元，Stripe 提示最低 365 元，Nanako Pay 可选](../assets/screenshots/wallet-channel-minimums.png)

## 验证与发布

| 检查 | 本地结果 |
| --- | --- |
| 前端生产构建：`cd web && bun run build:check` | 1,785 个 TypeScript 文件类型检查通过，生产资源构建成功。 |
| 前端测试：在 `web/` 运行 `bun run test` 和 `bun run test src/features/wallet` | 全部 326 个文件、3,758 个用例通过；其中钱包 7 个文件、49 个用例通过。 |
| Go：在仓库根目录运行 `go build -o /tmp/wallet-channel-minimums-gateway .` 和 `go test -count=1 ./controller` | 网关构建及控制器测试通过。[配置回归](../controller/topup_nanako_pay_test.go)通过真实处理函数逐项保存并读取两个门槛；现有用例覆盖 Stripe GBP 报价和 Nanako 模拟支付。 |
| 浏览器与静态检查 | Chromium 在 1280px 和 390px 宽度下验证了按钮状态、切换和模拟支付请求。变更的 TypeScript 文件 lint、格式检查通过；全仓前端 lint 在基线和本次分支均有相同的 142 个错误、64 个警告。 |

发布包含新钱包静态资源的构建即可，无需数据迁移或重新创建订单。若需回滚，恢复旧版静态资源（若随网关打包，则回滚对应构建）；已有订单及服务端回调不受此改动影响。上述支付验证使用本地模拟网关，未进行真实扣款。
