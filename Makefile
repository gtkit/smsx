.PHONY: tool fmt check test tag release-patch release-minor gittag delcommit
#########################################
#### 多模块发版 Makefile：根模块 + providers/* 各自独立 go.mod
#########################################

LINT_TARGETS ?= ./...

# ---- 发版配置（各包按需覆盖）----
# BUMP                   发版语义级别：patch（默认）/ minor；MAJOR 需建立 /v2 module，脚本拒绝
# RELEASE_REMOTE         发版推送的 remote 名
# COVERAGE_MIN           根模块覆盖率下限（百分比整数），0 表示不检查
# PROVIDER_COVERAGE_MIN  provider 子模块覆盖率下限；与根模块分开设，因为它们的
#                        代码大半是厂商 SDK 的请求拼装，可测面天然低于核心
# REQUIRE_CHANGELOG      1 表示 CHANGELOG.md 必须有对应版本条目，否则拒绝发版
BUMP                  ?= patch
RELEASE_REMOTE        ?= origin
COVERAGE_MIN          ?= 80
PROVIDER_COVERAGE_MIN ?= 65
REQUIRE_CHANGELOG     ?= 0

# 本仓库是多模块仓库：在根目录跑 ./... 覆盖不到 providers/*，
# 所以每一道门禁都必须逐模块执行。少跑一个模块，它就能带着编译错误发版。
#
# 根模块刻意不做 `go mod tidy -diff`：cmd/demo 演示 provider 注册因而 import 了
# 厂商包，tidy 会把它们写进根 go.mod。而"根模块零依赖"正是这个库存在的理由——
# 消费者只应为自己注册的 provider 付出依赖代价。

tool: ## 只读静态检查（不修改代码，格式化用 make fmt）
	@set -e; \
	for dir in . providers/*/; do \
		[ -f "$$dir/go.mod" ] || continue; \
		echo "▶️ golangci-lint run ($$dir)"; \
		(cd "$$dir" && golangci-lint run $(LINT_TARGETS)); \
	done; \
	unformatted=$$(gofumpt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "✗ 以下文件未按 gofumpt 格式化（运行 make fmt 修复）:"; echo "$$unformatted"; exit 1; \
	fi; \
	echo "✅ 静态检查通过"

fmt: ## 按 gofumpt 格式化代码（唯一允许写文件的格式化入口）
	gofumpt -l -w .

test: ## 逐模块跑 race 测试
	@set -e; \
	for dir in . providers/*/; do \
		[ -f "$$dir/go.mod" ] || continue; \
		echo "▶️ test ($$dir)"; \
		(cd "$$dir" && go test -race -count=1 -timeout=5m ./...); \
	done

## govulncheck 检查漏洞 go install golang.org/x/vuln/cmd/govulncheck@latest
check:
	@set -e; \
	for dir in . providers/*/; do \
		[ -f "$$dir/go.mod" ] || continue; \
		echo "▶️ govulncheck ($$dir)"; (cd "$$dir" && govulncheck ./...); \
		echo "▶️ gosec ($$dir)"; (cd "$$dir" && gosec -quiet ./...); \
	done

## ────────────────────────────────────────────────────────
## 发版: make release-patch / make release-minor
##
## 一条命令完成整个发布，顺序由脚本保证：
##   门禁 → bump version.go → 同步 provider 的 require → 提交
##   → 打核心 tag 并推送 → 再打 provider tag 并推送
##
## 顺序不可颠倒：provider 的 go.mod require 核心的新版本，
## 先发 provider 就是再次发布一个指向不存在版本的模块——
## 消费者只能靠 replace 兜住，而那条 replace 会被每个复制 go.mod 的项目继承。
##
## ⚠️ 不要用 `make -n release-patch` 预览：GNU make 的 -n 对含 $$(MAKE) 的
## 配方行不生效，release-* 是 $$(MAKE) 的包装，dry-run 会真实发版。
## tag 目标自身已内联全部门禁、不含 $$(MAKE)，`make -n tag` 才是安全的预览方式。
## ────────────────────────────────────────────────────────
tag:
	@set -e; \
	if [ -n "$$(git status --porcelain)" ]; then \
		echo "✗ 工作区不干净，发版前请先提交或清理："; git status --short; exit 1; \
	fi; \
	for dir in . providers/*/; do \
		[ -f "$$dir/go.mod" ] || continue; \
		echo "▶️ go vet ($$dir)"; (cd "$$dir" && go vet ./...); \
		echo "▶️ golangci-lint ($$dir)"; (cd "$$dir" && golangci-lint run $(LINT_TARGETS)); \
	done; \
	echo "▶️ gofumpt 只读检查"; \
	unformatted=$$(gofumpt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "✗ 以下文件未按 gofumpt 格式化（运行 make fmt 修复）:"; echo "$$unformatted"; exit 1; \
	fi; \
	for dir in . providers/*/; do \
		[ -f "$$dir/go.mod" ] || continue; \
		echo "▶️ test ($$dir)"; \
		(cd "$$dir" && go test -race -count=1 -timeout=5m ./...); \
	done; \
	for dir in . providers/*/; do \
		[ -f "$$dir/go.mod" ] || continue; \
		if [ "$$dir" = "." ]; then min=$(COVERAGE_MIN); else min=$(PROVIDER_COVERAGE_MIN); fi; \
		[ "$$min" -gt 0 ] 2>/dev/null || continue; \
		cov=$$(cd "$$dir" && go test -coverprofile=coverage.out ./... >/dev/null 2>&1; \
			go tool cover -func=coverage.out 2>/dev/null | awk '/^total:/ {gsub(/%/,"",$$3); print $$3}'; \
			rm -f coverage.out); \
		awk -v c="$$cov" -v m="$$min" -v d="$$dir" 'BEGIN { \
			if (c+0 < m+0) { printf "✗ %s 覆盖率 %.1f%% < %s%%\n", d, c+0, m; exit 1 } \
			printf "✓ %s 覆盖率 %.1f%%\n", d, c+0 }'; \
	done; \
	for dir in . providers/*/; do \
		[ -f "$$dir/go.mod" ] || continue; \
		echo "▶️ govulncheck ($$dir)"; (cd "$$dir" && govulncheck ./...); \
		echo "▶️ gosec ($$dir)"; (cd "$$dir" && gosec -quiet ./...); \
	done; \
	current=$$(grep -oE 'v[0-9]+\.[0-9]+\.[0-9]+' version.go | head -n1 | tr -d 'v'); \
	if [ -z "$$current" ]; then echo "✗ version.go 中未找到版本号"; exit 1; fi; \
	maj=$$(echo $$current | cut -d. -f1); \
	min=$$(echo $$current | cut -d. -f2); \
	patch=$$(echo $$current | cut -d. -f3); \
	case "$(BUMP)" in \
	  patch) new="v$$maj.$$min.$$((patch+1))" ;; \
	  minor) new="v$$maj.$$((min+1)).0" ;; \
	  major) echo "✗ MAJOR 需建立 /v2 模块（module path 加 /v2），仅 bump tag 是错误发布，不由本脚本处理，已拒绝"; exit 1 ;; \
	  *) echo "✗ BUMP 必须为 patch 或 minor（当前: $(BUMP)）"; exit 1 ;; \
	esac; \
	if git rev-parse -q --verify "refs/tags/$$new" >/dev/null; then \
		echo "✗ tag $$new 已存在。已发布的 tag 不重打、不强推，发错版本请发新 PATCH 修复"; exit 1; \
	fi; \
	notes=""; \
	if grep -qE "^## \[$$new\] - [0-9]{4}-[0-9]{2}-[0-9]{2}" CHANGELOG.md 2>/dev/null; then \
		notes=$$(awk -v h="## [$$new] -" 'index($$0, h) == 1 { f = 1; next } f && /^## / { exit } f && /^### / { next } f { print }' CHANGELOG.md | sed -e '/./,$$!d'); \
	elif [ "$(REQUIRE_CHANGELOG)" = "1" ]; then \
		echo "✗ CHANGELOG.md 缺少版本条目：## [$$new] - YYYY-MM-DD，发版前请先补齐"; exit 1; \
	fi; \
	printf "Bump (%s): v%s -> %s\n" "$(BUMP)" "$$current" "$$new"; \
	sed -E -i.bak 's/(const Version = ")([^"]+)(")/\1'"$$new"'\3/' version.go; \
	rm -f version.go.bak; \
	git add version.go; \
	for dir in providers/*/; do \
		[ -f "$$dir/go.mod" ] || continue; \
		sed -E -i.bak 's|(github.com/gtkit/smsx )v[0-9]+\.[0-9]+\.[0-9]+|\1'"$$new"'|' "$$dir/go.mod"; \
		rm -f "$$dir/go.mod.bak"; \
		git add "$$dir/go.mod"; \
		printf "  同步 %sgo.mod -> %s\n" "$$dir" "$$new"; \
	done; \
	git commit -m "chore(release): 发布 $$new"; \
	if [ -n "$$notes" ]; then \
		git tag -a "$$new" -m "$$(printf '版本 %s\n\n主要变更：\n%s\n' "$$new" "$$notes")"; \
	else \
		git tag -a "$$new" -m "$$(printf '版本 %s\n' "$$new")"; \
	fi; \
	git push $(RELEASE_REMOTE) HEAD; \
	git push $(RELEASE_REMOTE) "$$new"; \
	printf "✅ 核心已发布: %s\n" "$$new"; \
	for dir in providers/*/; do \
		[ -f "$$dir/go.mod" ] || continue; \
		mod=$${dir%/}; \
		t="$$mod/$$new"; \
		if git rev-parse -q --verify "refs/tags/$$t" >/dev/null; then \
			echo "⏭  $$t 已存在，跳过"; continue; \
		fi; \
		git tag -a "$$t" -m "$$(printf '%s %s\n' "$$mod" "$$new")"; \
		git push $(RELEASE_REMOTE) "$$t"; \
		printf "✅ %s\n" "$$t"; \
	done; \
	printf "Done: %s（核心 + %s 个 provider）\n" "$$new" "$$(ls -d providers/*/ 2>/dev/null | wc -l | tr -d ' ')"

release-patch: ## 发布 PATCH 版本（bug 修复 / 文档 / 内部重构）
	@$(MAKE) tag BUMP=patch

release-minor: ## 发布 MINOR 版本（向后兼容的新功能）
	@$(MAKE) tag BUMP=minor

## 查看最新 tag（核心，不含 provider 子模块）
gittag:
	git tag --sort=-version:refname -l 'v[0-9]*' | head -1

## 删除最近一次提交，但保留修改内容
delcommit:
	git reset --soft HEAD~1
