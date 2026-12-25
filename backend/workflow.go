package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/config"
	"github.com/itzujun/ai-code-workflow/backend/internal/handler"
	"github.com/itzujun/ai-code-workflow/backend/internal/middleware"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/httpx"
)

var configFile = flag.String("f", "etc/workflow.yaml", "the config file")

func main() {
	flag.Parse()
	// 支持把 DEEPSEEK_API_KEY 等写在 backend/.env 中，未设置的环境变量仍优先使用环境变量
	config.LoadDotEnv(".env", filepath.Join(filepath.Dir(*configFile), "..", ".env"))

	var c config.Config
	conf.MustLoad(*configFile, &c)
	sqlx.DisableStmtLog() // worker 定时轮询，逐条记录会淹没有用的日志；慢查询和错误仍会记录
	server := rest.MustNewServer(c.RestConf)

	// 先确认端口可用，避免重复启动时把另一个实例的任务标记为中断。
	l, err := net.Listen("tcp", net.JoinHostPort(c.Host, strconv.Itoa(c.Port)))
	logx.Must(err)
	logx.Must(l.Close())

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	svcCtx, err := svc.NewServiceContext(ctx, c)
	cancel()
	logx.Must(err)

	httpx.SetErrorHandlerCtx(apperr.Handle)
	server.Use(middleware.LocalOnly(c.AllowedOrigins))
	handler.RegisterHandlers(server, svcCtx)

	// 收到停止信号后立即终止子进程，不等 go-zero 的缓冲时间，避免再次按 Ctrl+C 时留下运行中的进程。
	proc.AddWrapUpListener(svcCtx.Worker.Stop)

	group := service.NewServiceGroup()
	defer group.Stop()
	group.Add(svcCtx.Worker)
	group.Add(server)
	fmt.Printf("Starting server at http://%s:%d\n", c.Host, c.Port)
	group.Start()
}
