package main

import (
    "system_service/observability"
    _ "system_service/routers"

    "github.com/beego/beego/v2/client/orm"
    "github.com/beego/beego/v2/core/logs"
    beego "github.com/beego/beego/v2/server/web"
    beecontext "github.com/beego/beego/v2/server/web/context"
    "github.com/beego/beego/v2/server/web/filter/cors"
    _ "github.com/go-sql-driver/mysql"
)

func main() {
    observability.ConfigureLogging()
    sqlConn, err := beego.AppConfig.String("sqlconn")
    if err != nil { logs.Error("database configuration unavailable") }
    _ = orm.RegisterDataBase("default", "mysql", sqlConn)

    beego.BConfig.Log.AccessLogs = false
    // Beego emits its dev access line at debug level even with AccessLogs disabled.
    logs.SetLevel(logs.LevelInformational)
    beego.BConfig.EnableErrorsRender = false
    beego.BConfig.EnableErrorsShow = false
    // The outer chain recovers panics, including those before BeforeRouter.
    beego.BConfig.RecoverFunc = func(_ *beecontext.Context, _ *beego.Config) {
        if p := recover(); p != nil { panic(p) }
    }
    beego.InsertFilterChain("*", observability.Chain)
    beego.InsertFilter("*", beego.BeforeRouter, observability.BeforeRouter)
    beego.InsertFilter("*", beego.BeforeRouter, cors.Allow(&cors.Options{
        AllowOrigins: []string{"http://localhost:3000", "http://localhost:3001", "http://localhost:8000"},
        AllowMethods: []string{"PUT", "PATCH", "POST", "GET", "DELETE"},
        AllowHeaders: []string{"Origin", "Content-Type", "X-Requested-With"},
        ExposeHeaders: []string{"Content-Length"},
        AllowCredentials: true,
    }))
    if beego.BConfig.RunMode == "dev" {
        beego.BConfig.WebConfig.DirectoryIndex = true
        beego.BConfig.WebConfig.StaticDir["/swagger"] = "swagger"
    }
    orm.Debug = false
    beego.Run()
}
