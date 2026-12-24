.PHONY: db api web test build

db: ## 创建本机数据库（已存在则跳过）
	@for d in ai_code_workflow ai_code_workflow_test; do \
		psql -h 127.0.0.1 -d postgres -Atc "SELECT 1 FROM pg_database WHERE datname='$$d'" | grep -q 1 || createdb -h 127.0.0.1 $$d; \
	done

api: ## 启动后端 http://127.0.0.1:8888
	cd backend && go run . -f etc/workflow.yaml

web: ## 启动前端 http://localhost:5173
	cd frontend && pnpm install --frozen-lockfile && pnpm dev

test:
	cd backend && go vet ./... && go test -race ./...
	cd frontend && pnpm test

build:
	cd backend && go build -o workflow .
	cd frontend && pnpm build
