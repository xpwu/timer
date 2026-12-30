package main

import (
	"context"
	"fmt"
	"github.com/xpwu/go-cmd/arg"
	"github.com/xpwu/go-cmd/cmd"
	_ "github.com/xpwu/go-cmd/cmd/printconf"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/go-tinyserver/http"
	"github.com/xpwu/timer/bboltdb"
	"github.com/xpwu/timer/core/task"
	"github.com/xpwu/timer/httpapi"
	"os"
)

func main() {
	cmd.RegisterKeepAliveCmd(cmd.DefaultCmdName, "start etler", func(args *arg.Arg) {

		arg.HookReadConfigTo(args)
		args.ParseAndRunHook()

		err := bboltdb.Init()
		if err != nil {
			log.Fatal(fmt.Sprintf("init bbolt db error: %s", err))
			os.Exit(2)
		}

		task.Start(context.Background())

		httpapi.AddAPI()
		http.Start()
	})

	cmd.Run()
}
