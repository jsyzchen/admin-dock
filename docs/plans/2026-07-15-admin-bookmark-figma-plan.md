# Admin Bookmark Figma Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** 在一个 Figma 文件中制作可对比的轻量控制台、Launchpad 两套桌面首页，以及共享的新增后台弹窗。

**Architecture:** 使用一个最小本地 token 集合统一颜色、间距与圆角；复用卡片、按钮、标签等组件实例；每个页面按顶部区、筛选区、内容区逐段搭建并逐段截图验证。

**Tech Stack:** Figma Design、Figma Plugin API、Auto Layout、Local Variables、Components

---

### Task 1: 建立 Figma 文件与设计基础

**Files:**
- Create: Figma 文件 `后台书签首页 · UI 对比`
- Reference: `docs/plans/2026-07-15-admin-bookmark-ui-design.md`

**Steps:**
1. 获取 Figma 账户与可用计划，创建 Design 文件。
2. 检查空文件、可用字体、现有库和可复用组件。
3. 锁定最小 token：画布、表面、文字、边框、品牌色、三种环境色、间距和圆角。
4. 创建必要变量与文本/阴影样式，并验证命名与作用域。

### Task 2: 建立复用组件

**Files:**
- Create: Figma local components for `Bookmark Card`、`Environment Badge`、`Primary Button`

**Steps:**
1. 先搜索已订阅库；只有不匹配时才创建本地组件。
2. 创建卡片、标签与按钮的最小状态。
3. 使用变量绑定颜色、间距、圆角与描边。
4. 通过结构检查和单组件截图验证。

### Task 3: 搭建方案 A

**Files:**
- Create: Figma frame `A · 轻量控制台`

**Steps:**
1. 创建 1440 × 960 外层画板和顶部导航。
2. 添加标题、站点数量、搜索框、添加按钮与环境筛选。
3. 使用组件实例组成 4 列书签卡片网格。
4. 截图检查密度、对齐、裁切和环境色。

### Task 4: 搭建方案 B

**Files:**
- Create: Figma frame `B · Launchpad`

**Steps:**
1. 创建 1440 × 960 外层画板与极简顶部栏。
2. 添加居中标题、大搜索框和环境胶囊筛选。
3. 使用相同示例数据组成 6 列图标宫格。
4. 截图检查留白、识别速度、对齐和文字层级。

### Task 5: 搭建共享新增弹窗并完成 QA

**Files:**
- Create: Figma frame `Shared · 新增后台弹窗`

**Steps:**
1. 创建 URL、Title、环境与 Icon 上传表单。
2. 添加默认生产环境、图标自动抓取状态和底部操作区。
3. 分别检查三张画板的节点结构、字体与截图。
4. 对发现的问题做定点修复，再输出最终截图与 Figma 链接。

