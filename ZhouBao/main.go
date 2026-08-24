package main

import (
	"flag"

	"zhoubao/internal/app"
)

func main() {
	trayOnly := flag.Bool("tray", false, "仅以托盘方式启动（开机自启时使用）")
	flag.Parse()

	app.Run(*trayOnly)
}
