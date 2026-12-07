package main

import (
	"billseditor/internal/app"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
)

func main() {
	var cfg app.Config
	var version bool
	flag.StringVar(&cfg.Folder, "folder", "", "Restrict discovery to this folder")
	flag.IntVar(&cfg.Port, "port", 0, "Loopback port (0 chooses an available port)")
	flag.BoolVar(&cfg.NoBrowser, "no-browser", false, "Print a local launch shortcut without opening a browser")
	flag.BoolVar(&cfg.Practice, "demo", false, "Use temporary fictional campaigns; never open game saves")
	flag.BoolVar(&version, "version", false, "Print version and exit")
	flag.Parse()
	if version {
		fmt.Println("Bills Must Be Paid Editor", app.Version, app.Build)
		return
	}
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Unexpected arguments; use --help.")
		os.Exit(2)
	}
	s, err := app.New(cfg)
	if err == nil {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		err = s.Run(ctx)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Editor:", err)
		os.Exit(1)
	}
}
