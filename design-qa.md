# Organization Detail Design QA

- Source visual truth: `/Users/randy/.codex/generated_images/019f64bd-0d1c-7930-b0c6-5bed90a0efdc/exec-6a9b0306-d4b3-4baf-b807-7e9b58a82190.png`
- Implementation screenshot: unavailable
- Viewport: 1708 x 953
- State: admin organization detail, members tab, active members filter

## Full-view Comparison Evidence

Blocked. The selected source visual was opened and inspected, but this Codex session has no available in-app or Chrome browser binding, so the updated local route could not be captured at the matching viewport.

## Focused Region Comparison Evidence

Blocked for the same reason. Typography, header and tab alignment, member-panel spacing, table density, status styling, and control sizing cannot be signed off from source code or build output alone.

## Findings

- [P1] Rendered implementation evidence is missing.
  - Location: `http://localhost:3201/admin/organizations/1`
  - Evidence: the source mock is available, but no post-change browser screenshot can be captured in this session.
  - Impact: visible fidelity and responsive behavior cannot be verified.
  - Fix: capture the updated members view at 1708 x 953, compare it with the source mock in one visual input, and resolve any P0/P1/P2 differences.

## Comparison History

- Initial pass: blocked before comparison because the implementation could not be captured.
- Fixes made: none from visual comparison; code-level formatting, lint, typecheck, and production build all pass.
- Post-fix visual evidence: unavailable.

## Implementation Checklist

- Capture the updated organization members page at 1708 x 953.
- Compare the capture with the selected source visual.
- Verify the settings button, tabs, active/history selector, add-member flow, role selector, and remove-member action.
- Check the browser console for errors.
- Fix any P0/P1/P2 mismatch and repeat the comparison.

## Follow-up Polish

- Review translated labels at narrower desktop and mobile widths once browser capture is available.

final result: blocked

---

# Lighting 首页设计核对

2026-12-18 · Product Design · 当时的首页原型（`企业首页接入原型/首页.html`） · [本地预览](http://127.0.0.1:42839/)

现行设计见[默认主页原型](docs/90-ui-ux/企业级控制台原型/默认主页.html)及[公开站与品牌设计规范](docs/90-ui-ux/公开站与品牌设计规范.md)。

检查对象为 web/src/features/home 的默认企业首页。用本地 HTTP 服务打开原型，在同一浏览器对照 React 生产构建。模拟站点状态为未登录、允许注册、有一条新精选公告、一条普通公告和两种联系方式。公告、域名、联系信息均为样例。未连接线上后台。

## 整页对照

[截图目录](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit)。下表整页尺寸同时为图片像素数和 CSS 尺寸。浏览器按 CSS 像素导出，桌面参考图设备像素比为 2，最终实现及手机截图为 1。对照时按每 CSS 像素对应一个图片像素处理，左右同时等比缩小，保留内容高度差。局部对照以各节顶部为起点。

| 视口（CSS px） | 原型 | 首轮实现 | 最终实现 |
| --- | --- | --- | --- |
| 1366 × 900 | [01-desktop-ref](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/01-desktop-ref.jpg) 1366 × 6288 | [01-desktop-app](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/01-desktop-app.jpg) 1366 × 6442 | [04-desktop](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/04-desktop.jpg) 1366 × 6416 |
| 390 × 844 | [02-mobile-ref](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/02-mobile-ref.jpg) 390 × 8611 | [02-mobile-app](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/02-mobile-app.jpg) 390 × 9064 | [05-mobile](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/05-mobile.jpg) 390 × 9168 |

![桌面整页，左侧为原型，右侧为修正后的首页](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/04-overview.jpg)
![手机整页，左侧为原型，右侧为修正后的首页](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/05-overview.jpg)

## 检查步骤和修正记录

1. **首屏与导航 · 通过**。首轮 [01-entry](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/01-entry.jpg)、[02-entry](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/02-entry.jpg) 显示开始接入按钮缺失，手机公告条挤到导航前面（P1），桌面品牌标识偏小（P2）。恢复主按钮、导航顺序和 38 px 桌面标识。复用站点页头，保留语言、登录和未读铃铛。复核主标题换行、插图卡片、蓝色按钮和背景分界，桌面标题纵向位置与原型相差 1 px。手机精简副标，极窄屏收起页头额外按钮，仍可从首屏测试连接。

![桌面首屏，左原型右实现](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/04-entry.jpg)
![手机首屏，左原型右实现](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/05-entry.jpg)

第二轮切换英文，发现 390 px 的按钮压住品牌名（P1，[03-en-small](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/03-en-small.jpg)），桌面出现导航折行（P2，[03-en-wide](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/03-en-wide.jpg)、[03-en-large](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/03-en-large.jpg)）。调整英文按钮尺寸、导航间距，按 390、1150、1366 px 宽复查。下图为 850 px 高视口的页头裁切。

![390 px 英文页头](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/04-en-mobile.jpg)
![1150 px 英文页头](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/04-en-wide.jpg)
![1366 px 英文页头](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/04-en-large.jpg)

2. **工具接入 · 通过**。首轮 [02-guide](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/02-guide.jpg) 中下载按钮显示长文件名，复制仅显示图标，账号操作占用教程前的空间（P2）。沿用 Button 和 CopyButton，恢复按钮文字，保留实际下载文件名。桌面账号操作放到标题右侧，手机移至教程后。复核 Codex 配置块、Qoder 自定义模型步骤和选中态。

![手机教程与代码块，左原型右实现](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/05-guide.jpg)

3. **连接测试 · 通过**。首轮 [02-test](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/02-test.jpg) 中地址和复制区拥挤（P2）。收紧地址行，保留可复制的 OpenAI Base URL，桌面测试面板相对原型下移约 32 px。检查 Responses 默认状态，切到 Qoder 后选择 Windows PowerShell，命令随协议更新。只核对生成的示例，未发送计费请求。

![默认连接测试，左原型右实现](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/04-test.jpg)
![实际操作，左为 Qoder 选中，右为 Windows PowerShell 示例](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/06-states.jpg)

4. **治理与监控 · 通过**。首轮 [01-ops](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/01-ops.jpg) 请求列表显示路径，缺少耗时（P2）。已改为时间与耗时，详情保留请求路径。切换组织负责人和失败筛选，选择 429 请求并返回对应测试，确认选中 Claude Messages。右侧展示切换后的界面。

![左为原型默认状态，右为组织视图和失败请求](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/07-ops.jpg)

5. **公告与联系 · 通过**。首轮 [01-news](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/01-news.jpg)、[02-news](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/02-news.jpg) 精选公告在普通列表重复，两个操作同样突出，联系章节缺少序号（P2）。精选和普通列表分开，主操作保留白色按钮，详情为次级链接，联系章节随公告是否存在编号。保留后台发布、置顶、NEW、未读、详情和多条精选切换。无封面时使用蓝色渐变与矢量闪电标识。复核联系卡片和模板按钮。保留正式站点页脚，故整页比原型长。

![公告与联系区域，左原型右实现](/Users/randy/.codex/visualizations/2026/12/17/01a284af-6757-7933-8ee2-0046b24c4857/home-audit/04-news.jpg)

## 验证和范围

- [x] 复核桌面及手机整页、局部、两种语言的页头，控制台未发现错误。
- [x] 已修复以上 P1、P2 问题，未发现 P0 或其他需要阻止本次交付的视觉偏差。
- [x] 4 个测试文件共 17 项通过，包含下载文件名、精选去重和公告链接。TypeScript、改动文件 Oxlint 和生产构建通过。测试环境提示不支持 window.scrollTo，锚点跳转另在浏览器检查。
- 视觉检查可确认按钮文字与布局。未做真机、读屏软件或完整 WCAG 审计，未登录线上系统实测发布、推送与外部联系。后续可用真实长标题及不同比例的运营封面复核换行与裁切。

final result: passed
