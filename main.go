package main

import (
	"context"
	"os"

	"system_service/internal/observability"
	_ "system_service/routers"

	"github.com/beego/beego/v2/client/orm"
	beego "github.com/beego/beego/v2/server/web"
	"github.com/beego/beego/v2/server/web/filter/cors"
	"github.com/go-sql-driver/mysql"
)

func main() {
	level, set := os.LookupEnv("LOG_LEVEL")
	if !set {
		level = beego.AppConfig.DefaultString("log_level", "info")
	}
	observability.ConfigureStdout(level)
	observability.ConfigureFramework()
	observability.Install(beego.BConfig, beego.BeeApp.Handlers)
	_ = mysql.SetLogger(observability.DriverLogger{})
	orm.Debug = false
	sqlConn, err := beego.AppConfig.String("sqlconn")
	if err != nil {
		observability.Logger(context.Background()).Error("database configuration unavailable")
		os.Exit(1)
	}
	if err := orm.RegisterDataBase("default", "mysql", sqlConn); err != nil {
		observability.Logger(context.Background()).Error("database registration failed")
		os.Exit(1)
	}

	beego.InsertFilter("*", beego.BeforeRouter, cors.Allow(&cors.Options{
		AllowOrigins:     []string{"http://localhost:3000", "http://localhost:3001", "http://localhost:8000"},
		AllowMethods:     []string{"PUT", "PATCH", "POST", "GET", "DELETE"},
		AllowHeaders:     []string{"Origin", "Content-Type", "X-Requested-With", "X-Request-Id", "X-Trace-Id", "X-Session-Id"},
		ExposeHeaders:    []string{"Content-Length", "X-Request-Id", "X-Trace-Id"},
		AllowCredentials: true,
	}))

	if beego.BConfig.RunMode == "dev" {
		beego.BConfig.WebConfig.DirectoryIndex = true
		beego.BConfig.WebConfig.StaticDir["/swagger"] = "swagger"
	}

	beego.Run()
}
