<!-- guide:chapters -->

## 接入准备

### 选择客户端 {#start}

用鼠标操作选桌面端，用终端选命令行。选好应用后，从注册跟到第一次对话。点击截图放大，再点想看的位置查看原图。

- [![](/guide-images/icon-codex.webp) **ChatGPT · Codex** 桌面端](#codex-desktop)
- [![](/guide-images/icon-claude.webp) **Claude Code** 桌面端](#claude-desktop)
- [![](/guide-images/icon-antigravity.webp) **Antigravity** 桌面端](#antigravity)
- [![](/guide-images/icon-deepseek.webp) **DeepSeek Harness** 桌面端](#harness)
- [![](/guide-images/icon-workbuddy.webp) **WorkBuddy** 桌面端](#workbuddy)
- [![](/guide-images/icon-opencode.webp) **OpenCode** 桌面端](#opencode)
- [![](/guide-images/icon-zcode.webp) **ZCode** 桌面端](#zcode)
- [![](/guide-images/icon-codex.webp) **Codex CLI** 命令行](#codex-cli)
- [![](/guide-images/icon-claudecode.webp) **Claude Code CLI** 命令行](#claude-cli)

#### 直接查看某个步骤

- [**注册和准备额度** 注册、充值、订阅或兑换](#account)
- [**创建 API 密钥** 按客户端选择分组，复制密钥](#apikey)
- [**CC Switch** 配置 Codex 或 Claude Code](#ccswitch)
- [**magpie** 给指定应用选择麋鹿云模型](#magpie)
- [**检查接入结果** 发送一句话，核对使用记录](#test)
- [**常见问题** 排查导入、认证、模型和扣费问题](#troubleshooting)

### 注册和准备额度 {#account}

已有余额或套餐？直接[创建 API 密钥](#apikey)。

#### 1. 打开麋鹿云注册页

如果先看到「正在确认访问环境」，按提示勾选验证，等待跳转。[打开麋鹿云首页](/)

![首次访问首页时的真人验证](/guide-images/home-check.webp "麋鹿云官网 | 2800x1845")

点首页右上角 **注册 / 免费试用**。已有账号就点旁边的「登录」，接着看第 4 步。

![首页右上角，注册按钮在登录右侧](/guide-images/start-register.webp "麋鹿云 · 同版本本地演示 | 3200x1845")

#### 2. 填写邮箱和密码

填自己能收信的邮箱，例如 QQ 邮箱或 Gmail。设置至少 6 位密码，再输入一次确认。邀请码、优惠码显示「可选」时可以留空。[打开注册页](/register)

![注册表单中的邮箱、密码和确认密码](/guide-images/register-form.webp "麋鹿云官网 | 2800x3050")

完成页面上的真人验证，阅读并勾选服务条款和使用政策，然后点 **继续**。

![按顺序完成验证、勾选条款、点击继续](/guide-images/register-continue.webp "麋鹿云官网 | 2800x3050")

#### 3. 用邮件中的验证码完成注册

如果出现「验证您的邮箱」，打开收件箱，复制最新邮件里的 **6 位验证码**。回到网页填写，若再次出现真人验证就先完成验证，再点 **验证并创建账户**。收不到时先查垃圾邮件，等倒计时结束再点重新发送。

![邮箱验证码输入框和验证并创建账户按钮](/guide-images/email-check.webp "麋鹿云 · 同版本本地演示 | 3075x2150")

#### 4. 登录并确认额度

注册后如果已经看到「仪表盘」，直接查看余额。仍在登录页时，输入注册邮箱和密码，完成页面验证、勾选条款，点 **登录**。[打开登录页](/login)

![登录页中的账号、密码、登录按钮和条款复选框](/guide-images/login.webp "麋鹿云官网 | 2800x2675")

仪表盘的「余额」用于按量付费。购买过订阅的用户再到「我的订阅」看套餐是否生效、额度是否可用。[仪表盘](/dashboard) · [我的订阅](/subscriptions)

![仪表盘中的可用余额和「我的订阅」入口](/guide-images/balance.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

#### 5. 没有可用额度时，选一种方式

**在线充值**　打开「充值/订阅」，在「充值」页签选金额和支付方式。核对实付金额及到账额度，点击底部支付按钮，按收银台提示付款。完成后刷新仪表盘。[去充值](/purchase)

![充值页面，依次选择金额、支付方式并确认支付](/guide-images/top-up.webp "麋鹿云 · 同版本本地演示 | 3325x2575")

<details>
<summary>购买订阅，查看套餐额度和分组</summary>

打开「充值/订阅」，点 **订阅**。[查看套餐](/purchase)

![充值和订阅两个页签的位置](/guide-images/plan.webp "麋鹿云 · 同版本本地演示 | 3325x2400")

先看期限、限额和型号。图里的「包月 100」支持 `gpt-6.1-sol`。首次购买点 **立即开通**，已订阅则显示「再买一份」。

![核对包月 100 的型号和开通按钮](/guide-images/plan-card.webp "麋鹿云 · 同版本本地演示 | 3325x2400")

选支付方式，核对当页显示的实付金额。点 **确认支付**，按收银台提示操作。

![选支付方式并确认，实付金额以自己的订单为准](/guide-images/plan-confirm.webp "麋鹿云 · 同版本本地演示 | 3325x2163")

付款完成后，打开「我的订阅」，确认显示 **有效**。记下这张卡片左上角的名称，创建密钥时要选同名分组。[我的订阅](/subscriptions)

![订阅卡片的分组名、有效状态、到期时间和已用额度](/guide-images/plan-active.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

</details>

<details>
<summary>已有兑换码，直接兑换</summary>

打开「兑换」，粘贴完整的卡密，注意大小写，点 **兑换**。根据卡密类型检查余额或订阅。[去兑换](/redeem)

![兑换码输入框和兑换按钮](/guide-images/redeem.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

</details>

确认有可用额度后，接下来[创建 API 密钥](#apikey)。

### 创建 API 密钥 {#apikey}

API 密钥让应用使用你的麋鹿云额度。**分组**决定能调用哪些模型、按什么价格计费。建议每个应用用一把密钥，方便查用量。

#### 1. 先看自己该选哪个分组

**已买套餐**　到「我的订阅」记下有效套餐的分组名和支持的型号。下表是按量付费示例，包月用户在第 3 步选择自己的订阅分组。[我的订阅](/subscriptions)

**用余额付费**　找到自己的应用，记下同一行的厂商和分组名。

| 应用 | 选择厂商 | 分组示例 | 模型 ID 示例 |
| --- | --- | --- | --- |
| Codex、DeepSeek Harness、WorkBuddy、OpenCode、ZCode | OpenAI | Codex-【Pro号池】 | `gpt-6.1-sol` |
| Claude Code 桌面端或 CLI | Anthropic | ClaudeCode-Ultra渠道 | `claude-sonnet-5-5` |
| Antigravity | 其他 | Gemini 4 | `gemini-4-neon` |

打开「模型广场」，查找目标型号。记下上方的**分组名**，点型号旁的复制图标取得**模型 ID**。以登录后显示的分组和价格为准。[打开模型广场](/model-plaza)

![Codex 分组下的模型 ID 和复制图标](/guide-images/model-gpt.webp "麋鹿云官网 · 模型广场 | 3150x2020")

上图的 **0.35x** 表示按渠道单价的 35% 计费。绿色「实付价格」已包含该倍率。高峰时段和思考等级可能有额外倍率，实际费用看「使用记录」。

![ClaudeCode 分组下的 Sonnet 模型 ID](/guide-images/model-claude.webp "麋鹿云官网 · 模型广场 | 3150x2020")

![Gemini 4 分组下的 Neon 模型 ID](/guide-images/model-gemini.webp "麋鹿云官网 · 模型广场 | 3150x2020")

#### 2. 打开创建窗口，给密钥起个名字

登录麋鹿云，点左边的 **API 密钥**。[打开 API 密钥](/keys)

![麋鹿云左侧菜单中的 API 密钥](/guide-images/key-menu.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

点右上角 **创建密钥**。

![API 密钥列表右上角的创建密钥按钮](/guide-images/key-new.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

填一个好认的名称，例如 **我的 Codex**。这个名字会出现在使用记录里。

![在名称栏填写我的 Codex](/guide-images/key-name.webp "麋鹿云 · 同版本本地演示 | 3475x2650")

#### 3. 选厂商，再选一个分组

在「厂商」选对应的协议类别，点 **选择分组**，在搜索框输入关键词。以下四种情况选一种。

**用订阅**　例如「包月 100」选 OpenAI，搜索 `包月`，点与你的订阅同名的一行。

![搜索包月，并选择已购买的订阅分组](/guide-images/plan-choose.webp "麋鹿云 · 同版本本地演示 | 3475x2650")

**用余额调用 GPT**　选 OpenAI，搜索 `Pro号池`，点与模型广场同名的一行。

![搜索并定位 Codex 的 Pro 号池分组](/guide-images/group-gpt.webp "麋鹿云 · 同版本本地演示 | 3475x2650")

**用余额调用 Claude**　选 Anthropic，搜索 `ClaudeCode-Ultra`，点支持目标型号的分组。

![搜索 ClaudeCode 并定位 Ultra 渠道](/guide-images/group-claude.webp "麋鹿云 · 同版本本地演示 | 3475x2650")

**用余额调用 Gemini**　选「其他」，搜索 `Gemini 4`，点对应分组。

![在其他类别中找到 Gemini 4 分组](/guide-images/group-gemini.webp "麋鹿云 · 同版本本地演示 | 3475x2650")

选好后，检查分组框里出现了完整名称，右上角显示 **已选 1 个**。

![核对分组名和已选 1 个的标记](/guide-images/key-chosen.webp "麋鹿云 · 同版本本地演示 | 3475x2650")

如果下方出现可多选的列表，核对刚选的一行已经打勾。第一次接入只选一个分组即可。

![已选分组左侧有勾，右侧显示倍率](/guide-images/group-chosen.webp "麋鹿云 · 同版本本地演示 | 3475x2650")

#### 4. 选扣费方式并创建

用套餐点 **订阅优先**。同时勾选了余额分组，套餐用完会转扣余额。只想用套餐就只勾订阅分组。

![选订阅分组后选择订阅优先](/guide-images/plan-priority.webp "麋鹿云 · 同版本本地演示 | 3475x2650")

用余额按量付费，选 **余额优先**。其他选项先保留默认值，「自定义密钥」保持关闭。核对名称和分组后点 **创建**。

![扣费优先级、关闭的自定义密钥选项和创建按钮](/guide-images/key-create.webp "麋鹿云 · 同版本本地演示 | 3475x2650")

#### 5. 找到新密钥，选择导入或复制

回列表找到刚创建的密钥。装好接入工具后，在同一行点 **导入到 CCS** 或 **导入到 magpie**。窗口窄时向右滚动表格查看操作栏。

![使用密钥、导入到 CCS 和导入到 magpie 的按钮位置](/guide-images/key-tools.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

手动填表时，点「API 密钥」列的剪贴板图标，再到应用的 API Key 输入框粘贴。以后也能回这一页重新复制。完整密钥只放在配置框里，避免发到对话或截图中。

![从我的 Codex 这一行复制完整密钥，密钥已遮挡](/guide-images/key-copy.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

<nav>

按客户端教程继续配置。可以直接填密钥，也可以用 [CC Switch](#ccswitch) 或 [magpie](#magpie) 导入。每个客户端选一种方式即可。

</nav>

## 接入工具

### CC Switch {#ccswitch}

适合 Codex 和 Claude Code。先在同一台电脑装好目标应用，确认已在麋鹿云[创建对应分组的密钥](#apikey)。

#### 1. 下载并启动 CC Switch

Windows 点 **下载 Windows 版**，双击安装包，按提示安装并打开。macOS 用户按芯片类型选包，安装到「应用程序」。[下载 CC Switch](https://ccswitch.io/zh/download)

![CC Switch 下载页中的系统选择和下载按钮](/guide-images/ccs-download.webp "CC Switch 官网 | 3100x2050")

#### 2. 从麋鹿云发起导入

切回浏览器，找到目标密钥所在行，点 **导入到 CCS**。网站会根据这把密钥的分组显示不同选项。[打开 API 密钥](/keys)

![在当前密钥右侧点击导入到 CCS](/guide-images/ccs-open.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

#### 3. 选对客户端

**Codex 桌面端和 CLI**　都选左边的 **Codex CLI (HTTP)**，两者会读取同一份本机配置。只有确认渠道和网络支持 WebSocket 时才选右边。

![选择 Codex 传输方式时点左边的 HTTP](/guide-images/ccs-codex.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

**Claude Code**　用鼠标操作 Claude 桌面应用就选右边的 **Claude Desktop**。在终端运行 `claude` 就选左边的 **Claude Code**。两种都用时，分别导入一次。

![Claude Code 命令行入口在左，Claude Desktop 桌面入口在右](/guide-images/ccs-claude.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

#### 4. 允许打开应用，确认导入

浏览器询问时点「打开 CC Switch」。核对**应用类型**、供应商 **麋鹿云** 和地址 `https://moosecloud.cc`。保留导入时生成的端点，点右下角 **导入**。下图以 Codex 为例。

![CC Switch 导入确认页中的麋鹿云名称、API 端点和导入按钮](/guide-images/ccs-confirm.webp "CC Switch · 本机实拍 | 3240x2280")

如果确认窗口中有启用开关，先打开它再点「导入」。

![打开导入窗口中的启用开关，再导入麋鹿云](/guide-images/ccs-activate.webp "CC Switch · 本机实拍 | 3240x2280")

看到「导入成功」后，继续完成下一步切换。

![CC Switch 显示麋鹿云已成功导入](/guide-images/ccs-added.webp "CC Switch · 本机实拍 | 3240x2280")

#### 5. 把麋鹿云切到使用中

点左侧刚导入的客户端。例如用 Codex，就点 **Codex**。

![CC Switch 侧栏的 Codex 入口](/guide-images/ccs-codex-nav.webp "CC Switch · 官方界面示例 | 3240x2280")

在顶部选 **直连**，找到「麋鹿云」，点右侧的 **▷ 切换**。图中是点击前的「未选择」状态。

![在 Codex 直连页点击麋鹿云右侧的三角形切换按钮](/guide-images/ccs-switch.webp "CC Switch · 本机实拍 | 3240x2280")

切换成功后，麋鹿云卡片右侧会显示 **使用中**。

![直连已生效的使用中标记](/guide-images/ccs-using.webp "CC Switch · 官方界面示例 | 3240x2280")

<details>
<summary>看到「需要路由」怎么操作？</summary>

点 **开始路由并使用它**。也可在顶部选「路由」→「开始路由」，再点麋鹿云卡片的「路由到此」。看到「路由中」后，保持 CC Switch 运行。

![路由页签与开始路由按钮](/guide-images/ccs-route.webp "CC Switch · 官方界面示例 | 3240x2280")

</details>

#### 6. 重新打开目标应用，开始新对话

保存手头的工作后从应用菜单点「退出」。Windows 还要检查系统托盘，macOS 可按 `Command + Q`。重新打开目标应用或新终端，再建一个会话。例如在 Codex 工作区点 **New chat**。

![重新打开桌面应用，在左上角选择 Codex，再点 New chat](/guide-images/codex-chat.webp "Codex 桌面端 · 界面示例 | 1365x923")

<nav>

按你安装的版本继续。

- [ChatGPT 中的 Codex](#codex-desktop) · [Codex CLI](#codex-cli)
- [Claude Code 桌面端](#claude-desktop) · [Claude Code CLI](#claude-cli)

</nav>

### magpie {#magpie}

magpie 把麋鹿云模型接到指定的应用。先装好你要用的客户端，在麋鹿云[创建对应分组的密钥](#apikey)。

#### 1. 下载并启动 magpie

按系统和芯片下载。Windows 电脑一般选 x64，ARM 处理器选 ARM。安装后打开 magpie，保持运行。[下载 magpie](https://usemagpie.ai/zh/#get)

![magpie 官网的下载按钮以及各系统选项](/guide-images/mp-download.webp "magpie 官网 | 3100x2050")

#### 2. 在麋鹿云点「导入到 magpie」

回到「API 密钥」，找到要用的密钥，点同一行的 **导入到 magpie**。如果浏览器询问，允许打开本机 magpie。[打开 API 密钥](/keys)

![密钥操作栏中的导入到 magpie 按钮](/guide-images/mp-open.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

确认窗口的名称会把「麋鹿云」和密钥名称放在一起。每个端点的域名都应是 `moosecloud.cc`。核对后点右下角 **添加**。重复导入同一把密钥时会显示「替换」。

![GPT 分组的麋鹿云名称、三个接口地址和添加按钮](/guide-images/mp-confirm.webp "magpie Web · 本机导入界面（演示密钥） | 3270x2130")

<details>
<summary>Claude 或 Gemini 4 分组的确认窗口</summary>

![Claude 密钥的麋鹿云端点](/guide-images/mp-confirm-claude.webp "magpie Web · 本机导入界面（演示密钥） | 3270x2130")

![Gemini 4 密钥的麋鹿云端点](/guide-images/mp-confirm-gemini.webp "magpie Web · 本机导入界面（演示密钥） | 3270x2130")

</details>

#### 3. 确认麋鹿云已添加

打开左侧「我的模型 → 供应商」。找到刚导入的 **麋鹿云**，确认右侧开关已开启，名称下方能看到模型数量。

![magpie 供应商列表中的麋鹿云、模型数量和开关](/guide-images/mp-providers.webp "magpie Web · 本机实拍 | 3270x2070")

<details>
<summary>没有弹出确认窗口？展开手动添加方法</summary>

在「供应商」点右上角 **添加供应商**。

![供应商列表右上角的添加供应商](/guide-images/mp-add.webp "magpie Web · 本机实拍 | 3270x2070")

再点右上角 **自定义供应商**。

![添加供应商页面右上角的自定义供应商入口](/guide-images/mp-manual.webp "magpie Web · 本机实拍 | 3270x2070")

名称填「麋鹿云」。根据密钥分组选一种协议，复制下表对应地址，粘贴到 Base URL。再粘贴自己的 API 密钥，点「获取模型」，或手填模型广场复制的模型 ID，最后点 **添加**。

| 用途 | 协议选项 | Base URL |
| --- | --- | --- |
| GPT 对话 | OpenAI 兼容 | `https://moosecloud.cc/v1` |
| Codex | OpenAI Responses | `https://moosecloud.cc/v1` |
| Claude | Anthropic 兼容 | `https://moosecloud.cc` |
| Gemini 4 分组 | Gemini 兼容 | `https://moosecloud.cc/v1beta` |

![以 GPT 对话为例，填麋鹿云名称、请求地址、密钥和模型后添加](/guide-images/mp-custom.webp "magpie Web · 本机实拍 | 3270x2070")

</details>

#### 4. 点「Agent → 本机」，找到应用

点击左边的 **Agent → 本机**。在右侧找到你要连接的应用。刚安装的应用可能在「未设置」里。找不到时先启动一次，再回 magpie 点圆形箭头刷新。

下面以 **OpenCode** 为例。使用其他应用时，找到对应的行，操作方法相同。

![magpie 本机页面中的应用列表和下方的未设置区域](/guide-images/mp-client.webp "magpie Web · 本机实拍 | 3270x2304")

#### 5. 选麋鹿云模型，开启应用右侧的开关

点 **OpenCode** 右侧的「默认」或模型名，选择带「麋鹿云」和密钥名称的 **GPT-6.1 Sol**。图中密钥叫「我的 Codex」。

![OpenCode 已勾选麋鹿云 GPT-6.1 Sol](/guide-images/mp-model.webp "magpie Web · 本机实拍 | 3270x2190")

打开这一行最右侧的开关。确认显示所选模型的名称或数量。

#### 6. 保持 magpie 运行，重启客户端

完全退出目标应用后重新打开，另建对话。在 OpenCode 的模型菜单里，找到 **magpie** 分组，选刚才勾选的「麋鹿云」型号。

![重启后在 OpenCode 里选择来自麋鹿云的模型](/guide-images/opencode-model.webp "OpenCode Web · 本机实测 | 3390x2298")

<nav>

最后[发送测试消息并核对记录](#test)。

</nav>

## 客户端教程

### ChatGPT · Codex 桌面端 {#codex-desktop}

请在 ChatGPT 桌面应用的 **Codex** 工作区使用麋鹿云密钥。普通网页聊天使用自己的账号服务。

> [注册麋鹿云并准备额度](#account)

> [创建一把 GPT 分组的密钥](#apikey)

#### 1. 安装带 Codex 的桌面应用

Windows 进商店点 **安装**。macOS 从 Codex 官网下载，打开安装包，把应用拖进「应用程序」。[Windows 下载](https://apps.microsoft.com/detail/9plm9xgg6vks?hl=zh-CN&gl=CN) · [Codex 官网](https://chatgpt.com/zh-Hans-CN/codex/)

![Windows 商店 ChatGPT 页面上的安装按钮](/guide-images/codex-download.webp "Microsoft Store · ChatGPT 下载页 | 3275x1725")

#### 2. 导入 GPT 密钥，切换到麋鹿云

第一次接入，先安装 **CC Switch**，再到麋鹿云的「API 密钥」页，点 GPT 密钥右侧的「导入到 CCS」。桌面版也选 **Codex CLI (HTTP)**。

> [CC Switch 下载、导入和切换](#ccswitch)

![桌面端与 CLI 都使用 Codex 的 HTTP 选项](/guide-images/ccs-codex.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

在 CC Switch 左侧选 **Codex**，打开 **直连**，找到「麋鹿云」，点这一行右侧的三角形切换按钮。看到 **使用中** 后，继续第 3 步。

![在 CC Switch 的 Codex 直连页找到麋鹿云，点击右侧的切换按钮](/guide-images/ccs-switch.webp "CC Switch · 本机实拍 | 3240x2280")

<details>
<summary>已用 magpie 管理 Codex？在这里启用麋鹿云</summary>

使用 magpie 时可跳过 CC Switch。打开 **Agent → 本机**，在 **Codex** 行选择麋鹿云密钥对应的 GPT 型号，打开最右侧的开关。保持 magpie 运行。

![在 magpie 本机列表的 Codex 行选择模型并打开开关](/guide-images/mp-codex.webp "magpie Web · 本机实拍 | 3270x2304")

> [查看 magpie 的下载和导入步骤](#magpie)

</details>

#### 3. 完全退出并重开，进入 Codex

保存工作后退出应用，Windows 检查系统托盘，macOS 按 `Command + Q`。重开后，在左上角切到 **Codex**，点 **New chat**（新对话）。如果左上角显示 **Work**，点 **New task**（新任务）。

![在桌面应用左上角选择 Codex，再点侧栏的 New chat](/guide-images/codex-chat.webp "Codex 桌面端 · 界面示例 | 1365x923")

#### 4. 选择本机项目

在输入框旁点 **Choose project**（选择项目）。第一次尝试可以在电脑上新建一个名为 `demo` 的空文件夹，再选中它。下图是 **Work** 布局。

![Work 布局中，先点左侧 New task，再点输入框上方的 Choose project](/guide-images/codex-project.webp "Microsoft Store · ChatGPT Work 界面示例 | 1599x900")

选好后，核对输入框旁的文件夹名。下图中，左侧项目和输入框下方都显示 `demo`。如果旁边有运行位置菜单，选 **Work locally**（在本机运行）。

![Codex 左侧项目和输入框下方的文件夹名一致，运行位置为 Work locally](/guide-images/codex-chosen.webp "Codex 桌面端 · 界面示例（项目名已替换） | 2902x2010")

#### 5. 检查模型，发第一条消息

点输入框右下角的模型名，选择你的密钥分组支持的 GPT 型号。把下面的测试句粘贴到输入框，点最右侧的向上箭头发送。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

![在 Codex 右下角选择模型，输入测试句，点向上箭头发送](/guide-images/codex-send.webp "Codex 桌面端 · 界面示例（项目名已替换） | 2902x2010")

收到 **2** 后，展开下方步骤，核对刚才使用的密钥、模型和请求时间。

> [核对麋鹿云使用记录](#test)

### Claude Code 桌面端 {#claude-desktop}

在 Claude 桌面应用的 **Code** 工作区对话。配置时选 **Claude Desktop**。

> [注册麋鹿云并准备额度](#account)

> [创建一把 Claude 分组的密钥](#apikey)

#### 1. 下载 Claude 桌面应用

选择当前电脑的系统，下载后运行安装包。安装完成后如果应用自动启动，先退出，配好后再打开。[下载 Claude](https://claude.com/download)

![Claude 下载页中的 Windows 安装包入口](/guide-images/claude-download.webp "Claude 官网 | 3075x2338")

#### 2. 选择 Claude Desktop 并启用麋鹿云

安装并打开 **CC Switch**。回到麋鹿云，找到 Claude 分组密钥，点「导入到 CCS」。在选择窗口点右边的 **Claude Desktop**。

> [CC Switch 下载、导入和切换](#ccswitch)

![图形界面用户选右边的 Claude Desktop](/guide-images/ccs-desktop-select.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

在 CC Switch 左侧点 **Claude Desktop**。点麋鹿云行的切换按钮。若提示「需要路由」，选「开始路由并使用它」，确认「路由中」并保持 CC Switch 运行。

![CC Switch 侧栏中 Claude Desktop 的位置](/guide-images/ccs-desktop.webp "CC Switch · 官方界面示例 | 3240x2280")

<details>
<summary>已用 magpie 管理 Claude Desktop？在这里启用麋鹿云</summary>

使用 magpie 时可跳过 CC Switch。打开 **Agent → 本机**，在 **Claude Desktop** 行点模型菜单，勾选「麋鹿云」下当前密钥分组支持的 Claude 型号，打开这一行的开关。保持 magpie 运行。

![在 magpie 的 Claude Desktop 行展开模型菜单，勾选麋鹿云的 Claude 型号](/guide-images/mp-desktop.webp "magpie Web · 本机实拍 | 3270x2304")

> [查看 magpie 的下载和导入步骤](#magpie)

</details>

#### 3. 重新打开桌面端，进入 Code

完全退出再打开 Claude，在侧栏顶部选 **Code**，再点 **＋ New** 新建会话。如果顶部只显示图标，鼠标停在 **‹/›** 上，确认提示为 **Code** 后点击。

![Claude 桌面端左上角的 Code 标签和下方的 New 按钮](/guide-images/claude-code.webp "Claude Code 桌面端 · macOS 界面示例 | 3040x2106")

<details>
<summary>侧栏里显示的是 New session？</summary>

在 **Chat、Cowork、Code** 三个标签中选 **Code**，点下方的 **＋ New session**。

![Windows 版本中，Code 位于 Cowork 右侧，New session 位于标签下方](/guide-images/claude-new.webp "Claude Code 桌面端 · Windows 界面示例 | 1903x989")

</details>

如遇登录或升级提示，先核对 Claude Desktop 配置是否生效。应用要求在线登录时，按提示完成登录，再重启。[桌面端快速入门](https://code.claude.com/docs/zh-CN/desktop-quickstart)

#### 4. 选本机文件夹

**输入框在窗口底部**　点输入框旁的环境菜单，选 **Local** 下的本机。再点旁边的文件夹按钮，选 **Open folder…**，打开自己的项目。图中选中的文件夹是 `Documents`，你会看到自己选择的文件夹名。

![Claude Code 窗口底部的 Local 和文件夹按钮，当前文件夹为 Documents](/guide-images/claude-project.webp "Claude Code 桌面端 · 底部输入框示例 | 3040x2106")

**输入框在窗口中央**　先点输入框下方的文件夹菜单（图中是 **New folder**），选 **Open a folder** 并打开项目。再点右侧的运行位置菜单，在 **Runs on** 下勾选 **Local**。

![Claude Code 居中输入框下方的文件夹菜单和 Runs on 菜单中勾选的 Local](/guide-images/claude-local.webp "Claude Code 桌面端 · 居中输入框示例 | 1920x1036")

#### 5. 选一个可用型号，发消息

点输入框右下方的模型名，选择你的密钥分组支持的 Sonnet 或 Opus。粘贴下面的测试句，点向上箭头或按回车发送。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

![在 Claude Code 中选择模型，输入测试句，点输入框右侧的向上箭头发送](/guide-images/claude-send.webp "Claude Code 桌面端 · 界面示例 | 1920x1036")

收到 **2** 后，展开下方步骤，核对刚才使用的密钥、模型和请求时间。

> [核对麋鹿云使用记录](#test)

### Antigravity {#antigravity}

这条路线用 **magpie** 给 Antigravity 桌面应用选择 Gemini 模型。创建密钥时选「其他」，再选支持 `gemini-4-neon` 的 **Gemini 4** 分组。

> [注册麋鹿云并准备额度](#account)

> [创建一把 Gemini 4 分组的密钥](#apikey)

#### 1. 安装 Antigravity 应用

在下载页选 Windows 或 macOS，在 **Antigravity 应用** 下下载安装包。普通 Windows 电脑通常选 x64。运行安装包并启动应用。[下载 Antigravity](https://antigravity.google/download/)

![下载页中选择 Windows 和 Antigravity 应用 x64 版本](/guide-images/antigravity-download.webp "Antigravity 官网 | 690x513")

#### 2. 完成首次设置

首次打开按提示在浏览器完成应用账号登录，再返回 Antigravity。看到工作偏好页时选最符合你的选项，点 **Continue**。读完并确认使用条款，进入主界面后退出应用。[官方入门说明](https://antigravity.google/docs/getting-started/)

![首次启动选择使用场景后点击 Continue](/guide-images/antigravity-setup.webp "Antigravity · 官方界面示例 | 1407x710")

#### 3. 让 magpie 显示麋鹿云的 Gemini 模型

从麋鹿云把 Gemini 密钥「导入到 magpie」。进入 **Agent → 本机 → Antigravity**，点右侧模型菜单，在麋鹿云分组里勾选 **Gemini 4 Neon**，并开启这一行。

> [展开 magpie 导入和启用步骤](#magpie)

#### 4. 新开对话

保持 magpie 运行，重开 Antigravity，点左上角的 **＋ New Conversation**。

![Antigravity 左上角的新对话按钮](/guide-images/antigravity-new.webp "Antigravity · 官方界面示例 | 268x119")

仅测试聊天可以保留 **No Project**，点下面的 **Ask anything** 输入框。

![No Project 和 Ask anything 输入框](/guide-images/antigravity-write.webp "Antigravity · 官方界面示例 | 1512x186")

#### 5. 对照模型名称并发送

点输入框左下方的模型名，选刚才勾选的 **Gemini 4 Neon**。菜单中当前选择的型号右边有对勾。

![模型菜单中的 Gemini 4 Neon 和勾选标记](/guide-images/antigravity-model.webp "Antigravity · 官方界面示例 | 387x227")

粘贴下面这句话，点右下角箭头。收到中文回答后，到麋鹿云检查刚才的请求。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

发送后，回答会出现在问题下方。到麋鹿云使用记录核对同一时段的成功请求。

> [核对麋鹿云使用记录](#test)

### DeepSeek Harness {#harness}

先用 **magpie** 接入麋鹿云 GPT 模型。想手填密钥可展开第 2 步的手动配置。

> [注册麋鹿云并准备额度](#account)

> [创建一把 GPT 分组的密钥](#apikey)

#### 1. 下载并打开 Harness

在产品页选择适合自己电脑的版本，下载安装包并运行。第一次打开后完成欢迎设置，让 magpie 能识别这个客户端。[下载 DeepSeek Harness](https://www.deepseek.com/harness/)

![DeepSeek Harness 官网中的 Windows 下载按钮](/guide-images/harness-download.webp "DeepSeek Harness 官网 | 1100x576")

#### 2. 给 DeepSeek Harness 选模型

将 GPT 密钥导入 magpie，在 **Agent → 本机** 搜索 **DeepSeek Harness**。点这一行的模型菜单，找到「麋鹿云」下的 **GPT-6.1 Sol**。

> [magpie 下载、导入和启用](#magpie)

也可以直接搜 `gpt-6.1-sol`。点带「麋鹿云」和密钥名称的结果，确认右侧出现对勾。

打开这一行右侧的开关。保持 magpie 运行，完全退出再重开 Harness。

<details>
<summary>想直接在 Harness 填密钥？展开手动配置</summary>

手动方式可以跳过 magpie。点 Harness 左下角 **更多 → 设置**。

![左下角更多菜单里的设置入口](/guide-images/harness-settings.webp "DeepSeek Harness Web · 本机实拍 | 3420x2262")

在设置左侧点 **模型**。

![设置中的模型页](/guide-images/harness-provider.webp "DeepSeek Harness Web · 本机实拍 | 3420x2262")

点 **添加模型提供商**。

![模型页面的添加模型提供商按钮](/guide-images/harness-add.webp "DeepSeek Harness Web · 本机实拍 | 3420x2262")

表单上方选 **自定义模型 API**。

![右侧的自定义模型 API 页签](/guide-images/harness-form.webp "DeepSeek Harness Web · 本机实拍 | 3025x2440")

Provider ID 填 `moosecloud`，显示名称填「麋鹿云」，API 协议选 **OpenAI Chat Completions**。把下面这行粘贴到「API 地址」。

```text
https://moosecloud.cc/v1
```

粘贴密钥，点「获取可用模型」或「添加模型」，填入 `gpt-6.1-sol`，再点 **创建提供商**。

![自定义模型 API 表单，显示名称麋鹿云，API 密钥留待本人填写](/guide-images/harness-custom.webp "DeepSeek Harness Web · 本机实拍 | 3025x2440")

</details>

#### 3. 新建会话，选择工作区

点左上角 **新会话**，中间会出现输入框。

![DeepSeek Harness 左上角的新会话入口](/guide-images/harness-new.webp "DeepSeek Harness Web · 本机实拍 | 3420x2262")

点输入框上方的文件夹菜单。只试聊天可先用「默认工作区」，需要操作项目时点 **添加工作区…**，选择自己的项目文件夹。

![默认工作区和添加工作区选项](/guide-images/harness-folder.webp "DeepSeek Harness Web · 本机实拍 | 3420x2262")

#### 4. 切到聊天模式，核对模型并发送

点工作区旁的 **标准模式**，改选 **聊天模式**。第一次测试用这个模式就可以直接问答。

![在模式菜单选聊天模式](/guide-images/harness-mode.webp "DeepSeek Harness Web · 本机实拍 | 3420x2262")

点输入框右下的模型名，再点菜单第一行 **模型**。

![从输入框打开模型子菜单](/guide-images/harness-model-menu.webp "DeepSeek Harness Web · 本机实测 | 3420x2262")

选「Magpie」下的 **GPT-6.1 Sol · 麋鹿云 我的 Codex**。手动配置的用户在「麋鹿云」下选同一型号。

![输入框的模型菜单和当前选中的麋鹿云配置](/guide-images/harness-model.webp "DeepSeek Harness Web · 本机实拍 | 3420x2262")

复制测试句，粘贴到输入框，点蓝色向上箭头。等到助手给出文字回答后再核对记录。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

![已填入测试句的 Harness 对话框、模型和蓝色发送键](/guide-images/harness-send.webp "DeepSeek Harness Web · 本机实拍 | 3420x2262")

#### 5. 对照回复和使用记录

这次在 **17:41** 收到「1 加 1 等于 2」。在[使用记录](/usage)里按发送时间和密钥找 `gpt-6.1-sol` 的成功记录。

![DeepSeek Harness 聊天模式下的真实回复](/guide-images/harness-response.webp "DeepSeek Harness Web · 本机实测 | 3420x2262")

![17:41:42 的 GPT 对话请求，输入 177、输出 13，合计 190 Token](/guide-images/harness-usage.webp "麋鹿云 · 同版本演示站实测 | 3725x2395")

[查看使用记录的筛选步骤](#test)

### WorkBuddy {#workbuddy}

WorkBuddy 可以在设置里直接添加麋鹿云。下面用 **OpenAI 兼容的 Chat Completions** 接口。已用 magpie 的用户可在第 2 步跳到第 5 步。

> [注册麋鹿云并准备额度](#account)

> [创建一把 GPT 分组的密钥](#apikey)

#### 1. 安装并登录 WorkBuddy

把鼠标移到 **立即下载 WorkBuddy**，选择带「当前设备」标记的版本。[下载 WorkBuddy](https://www.workbuddy.cn/)

![下载菜单，图中设备为 Windows](/guide-images/workbuddy-download.webp "WorkBuddy 官网 | 951x416")

<details>
<summary>Windows 安装包打开后怎么选？</summary>

打开安装包后按向导选择安装范围和目录。安装完成时保留「运行 WorkBuddy」勾选并点 **完成**。

</details>

点 **登录**，在浏览器登录 WorkBuddy 账号后切回应用。麋鹿云密钥填在「模型」设置里。

![WorkBuddy 登录后的主界面和新建任务入口](/guide-images/workbuddy-home.webp "WorkBuddy 客户端 | 1920x1225")

#### 2. 打开模型设置

点左下角头像，进入「设置 → **模型**」，再点右上角 **添加模型**。已经打开对话时，也能在模型菜单底部点 **配置自定义模型**。[WorkBuddy 模型说明](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Model)

<details>
<summary>已使用 magpie？用它接入后直接去第 5 步</summary>

在 magpie 的「Agent → 本机」选 **WorkBuddy**，在模型菜单勾选麋鹿云的模型，打开该行开关。保持 magpie 运行，重启 WorkBuddy，在新任务的模型菜单中选它。

> [查看 magpie 完整步骤](#magpie)

</details>

#### 3. 添加自定义模型

展开「提供商」下拉列表，滑到 **其他**，选 **自定义 / Custom**。「接口地址」复制下面的完整一行。「API KEY」粘贴从麋鹿云复制的密钥。「模型名称」填分组中的模型 ID，例如 `gpt-6.1-sol`。

```text
https://moosecloud.cc/v1/chat/completions
```

![WorkBuddy 添加模型窗口，输入框留空供逐项填写](/guide-images/workbuddy-fields.webp "WorkBuddy · 本机空白表单 | 771x928")

#### 4. 保存模型

分组支持工具调用时，可勾选「高级配置」里的 **工具调用**。「自定义协议」保持关闭。其他项先用默认值，点右下角 **保存**。

#### 5. 新建任务并发送

点左侧 **新建任务**。输入框下方点 **选择分组**（部分版本叫「选择工作空间」）→「选择本地文件夹」，选自己的项目或空文件夹。

点右下角「快速」或模型名，在「自定义模型」里选刚保存的型号。通过 magpie 接入时选麋鹿云模型。粘贴测试句，点向上箭头。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

等待 WorkBuddy 在问题下方显示回答。

到麋鹿云[使用记录](/usage)按发送时间和 API 密钥筛选，确认出现模型 ID 对应的成功请求。

### OpenCode {#opencode}

通过 **magpie** 使用麋鹿云 GPT。

> [注册麋鹿云并准备额度](#account)

> [创建一把 GPT 分组的密钥](#apikey)

#### 1. 安装 OpenCode 桌面端

打开产品页，找到 **Desktop**，点击对应系统的下载按钮，安装后启动一次。出现项目选择框时，选自己的项目，也可以新建一个空文件夹用于测试。[下载 OpenCode](https://opencode.ai/zh/product)

![OpenCode 产品页 Desktop 区域的下载按钮](/guide-images/opencode-download.webp "OpenCode 官网 | 460x225")

下面的 OpenCode 操作截图来自 Web 界面，桌面版的按钮位置可能略有差异。

#### 2. 为 OpenCode 启用麋鹿云模型

按[通用 magpie 步骤](#magpie)导入 GPT 密钥，在 **Agent → 本机 → OpenCode** 的模型菜单里搜 `gpt-6.1-sol`，勾选对应「麋鹿云」密钥的 **GPT-6.1 Sol**。

> [magpie 下载、导入和启用](#magpie)

![OpenCode 模型菜单中，勾选麋鹿云 GPT-6.1 Sol](/guide-images/mp-model.webp "magpie Web · 本机实拍 | 3270x2190")

打开右侧开关，确认 OpenCode 这一行已启用。保持 magpie 运行，完全退出再重开 OpenCode。

#### 3. 打开项目，新建会话

点顶部会话标签旁边的 **＋**。

![OpenCode 顶部新建会话的加号](/guide-images/opencode-new.webp "OpenCode Web · 本机实测 | 3390x2298")

看输入框下方是否已经显示目标文件夹名。要更换项目时，点文件夹名旁的下拉箭头。

![当前项目 hello 旁边的下拉箭头](/guide-images/opencode-project.webp "OpenCode Web · 本机实测 | 3390x2298")

点 **添加项目**，或按 `Ctrl + O`。

![项目选择器中的添加项目](/guide-images/opencode-add.webp "OpenCode Web · 本机实测 | 3390x2298")

找到测试文件夹，点 **选择文件夹**。

![选择文件夹按钮](/guide-images/opencode-folder.webp "OpenCode Web · 本机实测 | 3390x2298")

#### 4. 选择麋鹿云模型

点输入框下方的模型名，搜索 `gpt-6.1-sol`，选 **GPT-6.1 Sol · 麋鹿云 我的 Codex**。密钥名称以你创建的为准。[查看模型选择说明](https://usemagpie.ai/docs/zh/opencode-models)

![OpenCode 模型搜索列表中 magpie 下的麋鹿云选项](/guide-images/opencode-model.webp "OpenCode Web · 本机实测 | 3390x2298")

#### 5. 发送测试消息

确认输入框下方出现选中的型号，粘贴下面这句话，点右侧向上箭头或按回车。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

![OpenCode 输入测试句，底部显示模型和发送键](/guide-images/opencode-send.webp "OpenCode Web · 本机实测 | 3390x2298")

#### 6. 等待回复

这次在 **18:07** 收到回复。核对[使用记录](/usage)里同一时间的密钥、模型和状态。

![OpenCode 使用麋鹿云 GPT-6.1 Sol，回复「1 加 1 等于 2。」](/guide-images/opencode-response.webp "OpenCode Web · 本机实测 | 3390x2298")

> [核对麋鹿云使用记录](#test)

### ZCode {#zcode}

用支持 **Responses** 的 GPT 分组，把 **麋鹿云** 添加到 ZCode。

> [注册麋鹿云并准备额度](#account)

> [创建一把 GPT 分组的密钥](#apikey)

#### 1. 安装并打开 ZCode

在「全部下载」选择系统和芯片，普通 Windows 电脑通常选 Windows (64 位)。双击安装包按提示安装。[下载 ZCode](https://zcode.z.ai/cn#all-downloads)

![ZCode 各系统安装包和 Windows 64 位下载位置](/guide-images/zcode-download.webp "ZCode 官网 | 1512x404")

首次启动点 **浏览器授权登录**，完成 ZCode 账号授权并回到应用。麋鹿云密钥在「模型设置」中填写。

![ZCode 欢迎页的浏览器授权登录入口](/guide-images/zcode-login.webp "ZCode 客户端界面 | 2536x1736")

#### 2. 进入模型设置

打开应用菜单，点 **设置**。在「模型设置」页点右上角的 **添加供应商**。[ZCode 配置说明](https://zcode.z.ai/cn/docs/configuration)

<details>
<summary>已使用 magpie？用它接入后跳过第 3 步，直接进行第 4 步</summary>

在 magpie 的「Agent → 本机」里找到 **ZCode**，点模型菜单，勾选「麋鹿云」下的 GPT 模型并打开右侧开关。保持 magpie 运行，完全退出并重开 ZCode。

> [查看 magpie 完整步骤](#magpie)

</details>

#### 3. 创建麋鹿云供应商

滑到「其他」，点 **创建自定义供应商**，名称填 **麋鹿云**。

复制下方地址填入 **Base URL**。API 格式选 **Responses (/responses)**，再粘贴自己的 API Key。点「添加模型」，填当前分组支持的模型 ID，例如 `gpt-6.1-sol`，打开那一行的开关并保存。

```text
https://moosecloud.cc/v1
```

检查麋鹿云供应商右上角的总开关已开启。可以点模型右侧的小插头 **测试模型**。它会发起真实请求，可能产生用量。

#### 4. 新建项目和任务

回到主界面，点左上角 **新建任务**。

点输入框上方的 **选择项目**。

第一次用点「创建项目」，填项目名，选「此电脑」，点「添加文件夹」，选自己的项目或一个空目录，再点 **创建项目**。

![ZCode 创建项目窗口中的文件夹选择列表](/guide-images/zcode-folder.webp "ZCode · 本机实拍 | 1072x966")

看到「信任这些文件夹吗？」时，核对列出的路径，确认是自己选的目录，再点 **信任文件夹并创建**。

![ZCode 信任文件夹确认窗口](/guide-images/zcode-trust.webp "ZCode · 本机实拍 | 944x566")

#### 5. 切换到麋鹿云模型并提问

核对项目名。点输入框右下的模型菜单，从麋鹿云或 magpie 分组选刚配置的模型。粘贴测试句，点右下角向上箭头。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

运行结束后，在任务回答区域查看回复。再到麋鹿云[使用记录](/usage)按发送时间和 API 密钥筛选，确认该模型的请求成功。

### Codex CLI {#codex-cli}

在终端里使用 Codex。喜欢点按钮可选 [Codex 桌面端](#codex-desktop)。

> [注册麋鹿云并准备额度](#account)

> [创建一把 GPT 分组的密钥](#apikey)

#### 1. 在终端安装 Codex

Windows 在开始菜单搜索并打开 **PowerShell**。macOS 在「应用程序 → 实用工具」打开「终端」，Linux 打开终端。**只复制适合你系统的一条命令**，粘贴后按回车，等安装完成。[Codex 官方安装说明](https://github.com/openai/codex)

**Windows PowerShell**

```powershell
powershell -ExecutionPolicy ByPass -c "irm https://chatgpt.com/codex/install.ps1 | iex"
```

**macOS / Linux**

```bash
curl -fsSL https://chatgpt.com/codex/install.sh | sh
```

![Codex 官方安装页，上面是 macOS 和 Linux 命令，下方是 Windows 命令](/guide-images/codex-install.webp "Codex CLI · 官方安装文档 | 1309x403")

#### 2. 导入 GPT 密钥

先装好 CC Switch，再到麋鹿云点「导入到 CCS」→ **Codex CLI (HTTP)**，在 CC Switch 的 Codex 页切到「麋鹿云」，确认显示「使用中」。已给同一电脑的 Codex 桌面版配好时，直接检查当前状态即可。

> [CC Switch 下载、导入和切换](#ccswitch)

![从密钥列表导入时选择 Codex CLI HTTP](/guide-images/ccs-codex.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

已经使用 magpie 时，可改用 **Codex** 行的麋鹿云模型，打开开关后保持 magpie 运行。

> [使用 magpie 接入](#magpie)

#### 3. 在项目文件夹里启动 Codex

新建一个空文件夹 `moose-demo`。Windows 进入这个文件夹，在空白处右键点「在终端中打开」。macOS 或 Linux 可以在新终端中输入 `cd` 和一个空格，拖入文件夹后按回车。再运行下面的命令。

```bash
codex
```

首次使用时按提示核对当前目录。看到 Codex 输入区后可输入 `/model`，按回车检查型号，用方向键选择分组支持的模型，再按回车确认。

![Codex CLI 提示可以使用 /model 查看或切换模型](/guide-images/codex-model.webp "Codex CLI · 官方终端示例 | 1406x208")

#### 4. 在 Codex 提示符后发送

在 **Ask Codex to do anything** 这一行粘贴问题，按回车提交。收到数字 2 后再核对麋鹿云使用记录。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

![Codex CLI 的提问输入位置](/guide-images/codex-terminal.webp "Codex CLI · 官方终端示例 | 912x116")

运行后，终端会显示 Codex 的文字回复。确认回答为 **2**，再到麋鹿云检查同一时段的使用记录。

> [核对麋鹿云使用记录](#test)

### Claude Code CLI {#claude-cli}

这里用终端启动 `claude`。要用带窗口的应用，请选 [Claude Code 桌面端](#claude-desktop)。

> [注册麋鹿云并准备额度](#account)

> [创建一把 Claude 分组的密钥](#apikey)

#### 1. 在终端安装 Claude Code

Windows 在开始菜单搜索 **PowerShell** 并打开。macOS 在「应用程序 → 实用工具」打开「终端」，Linux 打开终端。复制对应系统的一条命令，粘贴后按回车，等待安装完成。[Claude Code 官方快速入门](https://code.claude.com/docs/zh-CN/quickstart)

**Windows PowerShell**

```powershell
irm https://claude.ai/install.ps1 | iex
```

**macOS / Linux**

```bash
curl -fsSL https://claude.ai/install.sh | bash
```

![Claude Code 官方安装文档中的两种终端命令](/guide-images/claude-install.webp "Claude Code · 官方安装文档 | 1014x531")

#### 2. 导入 Claude 密钥，切换到命令行入口

先装好 CC Switch，再到麋鹿云点「导入到 CCS」，选择左边的 **Claude Code**，核对麋鹿云域名并确认导入。

> [CC Switch 下载、导入和切换](#ccswitch)

![命令行用户选择左边的 Claude Code](/guide-images/ccs-cli-select.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

在 CC Switch 左侧点 **Claude Code**，在麋鹿云那一行点「切换」，看到「使用中」后再打开终端。

如果你使用 magpie，就在 **Claude Code** 行点「默认」，选择「麋鹿云」下、且属于当前密钥分组的 Sonnet 模型并开启开关，保持 magpie 运行。

> [使用 magpie 接入](#magpie)

#### 3. 在项目文件夹里启动 Claude Code

先建一个空文件夹 `moose-demo`。Windows 在文件夹空白处右键，选「在终端中打开」。macOS 或 Linux 在新终端输入 `cd` 和一个空格，再把文件夹拖进终端，按回车。接着运行下面的命令。

```bash
claude
```

![只输入 claude，回车后看到 Claude Code 版本号](/guide-images/claude-launch.webp "Claude Code CLI · 官方终端示例 | 1308x362")

首次运行时按提示核对当前项目目录。看到 Claude Code 提示符后，可以输入 `/model`，选分组支持的 Sonnet 型号，按回车确认。

![Claude Code 命令行启动后的输入区域](/guide-images/claude-terminal.webp "Claude Code CLI · 官方终端演示 | 1149x299")

#### 4. 提问并等待回答

粘贴测试句，按回车。回复会出现在问题下方。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

出现回复后，到麋鹿云使用记录核对同一时段的成功请求。

> [核对麋鹿云使用记录](#test)

## 验证与排错

### 检查接入结果 {#test}

#### 1. 发一句有明确答案的问题

以 OpenCode 为例。在客户端开新会话，检查模型名，粘贴并发送下方文字。看到回答为 2 后，接着核对使用记录。

```text
你好！这是连接测试。请直接用中文回答：1 加 1 等于几？不要调用工具。
```

![以 OpenCode 为例，确认麋鹿云模型、粘贴测试句并发送](/guide-images/opencode-send.webp "OpenCode Web · 本机实测 | 3390x2298")

#### 2. 确认收到回答

看到回答里有 **2**，说明客户端收到了模型的回复。接下来还要确认用的是刚才创建的麋鹿云密钥。

![OpenCode 收到“1 加 1 等于 2”的回复，底部可见所用的麋鹿云模型](/guide-images/opencode-response.webp "OpenCode Web · 本机实测 | 3390x2298")

#### 3. 在麋鹿云按密钥筛选

点麋鹿云左侧的[使用记录](/usage)，在「时间范围」选 **今天**，点 **应用**。如果刚过零点，选「近24小时」。

![在使用记录选今天，点应用](/guide-images/usage-time.webp "麋鹿云 · 同版本演示站实测 | 3725x2395")

向下滚过图表，在「API 密钥」下拉框选刚才创建的名字，例如 **我的 Codex**。

![选择我的 Codex](/guide-images/usage-key.webp "麋鹿云 · 同版本演示站实测 | 3725x2395")

核对名称，点 **刷新**。如果列表为空，点「重置」，再按密钥和时间查一次。

![选好的密钥和刷新按钮](/guide-images/usage-filter.webp "麋鹿云 · 同版本演示站实测 | 3725x2395")

#### 4. 看时间、密钥、模型和状态

找到刚才发送时间附近的新记录，核对密钥名称、模型和绿色 **成功** 标记。一次对话可能还会生成标题或摘要，出现多条调用很常见。费用和 Token 用量也在同一行。

![18:07:40 的 OpenCode 请求，密钥为我的 Codex，模型为 gpt-6.1-sol，状态成功](/guide-images/usage-record.webp "麋鹿云 · 同版本演示站实测 | 3725x2395")

<details>
<summary>表格里找不到时间列？</summary>

向右滚动到「时间」列，或点「列设置」，暂时取消勾选推理强度、端点和 IP。

![在列设置里隐藏不需要的列](/guide-images/usage-columns.webp "麋鹿云 · 同版本演示站实测 | 3725x2395")

</details>

图中 **17:41:42** 是 DeepSeek Harness，**18:07:40** 是 OpenCode。两次测试都通过 magpie 和同版本演示站调用麋鹿云 `gpt-6.1-sol`。请按自己的发送时间查找。

**客户端看到了回答，站内也有对应的成功记录**，接入就完成了。可以继续问一个实际问题，例如「帮我列出这个项目的启动步骤，先只说明，不改文件」。

### 常见问题 {#troubleshooting}

#### 点了导入，应用没弹出

在当前电脑安装并启动工具，再用这台电脑的浏览器点导入。浏览器询问时点「打开」。使用 magpie 还可以按[手动添加方法](#magpie)填写。

如果要核对原生配置，点密钥所在行的「使用密钥」，再选对应客户端页签。网页里出现的完整配置可能包含密钥，请自行保管。[打开 API 密钥](/keys)

![使用密钥窗口中的客户端页签和认证方式](/guide-images/key-use.webp "麋鹿云 · 同版本本地演示 | 3425x2225")

#### 工具里显示导入成功，应用里却没有麋鹿云模型

- CC Switch 要在正确的客户端页点「切换」，看见「使用中」或「路由中」。Claude Desktop 和 Claude Code 是两个入口。
- magpie 除了「供应商」页，还要在「Agent → 本机」为目标应用选模型、打开开关。显示「默认」时再点一下模型菜单，选麋鹿云下的型号。
- 保存工作，彻底退出客户端，再打开新会话。使用 magpie 或 CC Switch 路由时保持工具运行。

#### 命令行提示找不到 codex 或 claude

安装完成后关闭原来的终端，重新打开终端，运行 `codex --version` 或 `claude --version`。能看到版本号后，再进入项目目录启动。Windows 用户请核对安装命令是在 PowerShell 里运行的。

#### 收到了回复，使用记录里没有新请求

核对登录的是创建密钥时的账号。重置使用记录的筛选条件，按时间查找。再检查客户端当前选择的模型和接入工具对应的密钥。ChatGPT 桌面用户要在 **Codex** 工作区测试。[检查接入结果](#test)

#### 提示 401、403 或认证失败

回密钥列表检查是否启用、是否过期、是否选了正确分组。手填时点剪贴板图标重新复制，替换旧值，检查首尾空格。403 还应确认当前分组有目标模型权限，以及密钥是否设置了 IP 限制。

#### 提示 402、余额不足或套餐额度用完

检查余额、订阅有效期、剩余额度和密钥扣费优先级。套餐要覆盖当前分组。付款后未到账，先到「订单」核对状态。已支付仍未到账时，向站内客服提供订单号和支付时间。[我的订阅](/subscriptions) · [我的订单](/orders)

#### 提示 404 或模型不存在

从[模型广场](/model-plaza)复制当前分组的实际模型 ID，尤其留意大小写、点号和短横线。再核对地址，避免重复拼接 `/v1/v1`。网站一键导入的配置优先保留工具生成的地址。

| 手动配置位置 | 地址 |
| --- | --- |
| Claude 原生接口、CC Switch 的 Codex 导入端点 | `https://moosecloud.cc` |
| OpenAI 兼容 Base URL、ZCode Responses | `https://moosecloud.cc/v1` |
| WorkBuddy 接口地址 | `https://moosecloud.cc/v1/chat/completions` |
| magpie 的 Gemini 4 原生接口 | `https://moosecloud.cc/v1beta` |

#### 提示 429、连接失败，或只收到一半回复

429 表示当前请求受到频率或并发限制，暂停并行任务，按提示等待后再试。如果提示读取请求失败、超时或回复中断，先用短问题新开会话，检查网络和工具是否还在运行。启用了代理时，确认 `127.0.0.1` 和 `localhost` 可以直连本机。仍有问题时，给客服提供时间、客户端名、模型和错误提示。

#### 密钥发错地方了怎么办？

立刻找到那一行，点 **禁用**，创建新密钥，重新导入所有使用旧密钥的应用。再到「使用记录」核对近期用量。[管理密钥](/keys)

![在密钥操作栏点禁用，立即停止使用旧密钥](/guide-images/key-revoke.webp "麋鹿云 · 同版本本地演示 | 3425x2225")
