package main

import (
	"fmt"
	tui "gorpcchat/client"
	"gorpcchat/server"
	"log"
	"os"

	"github.com/alexflint/go-arg"
)

type ServerCmd struct{}
type ClientCmd struct {
	Server string `arg:"positional"`
	Port   int    `arg:"--port"`
}

type args struct {
	Server *ServerCmd `arg:"subcommand:server"`
	Client *ClientCmd `arg:"subcommand:client"`
}

func (args) Version() string {
	return "0.1"
}

func main() {
	var args args
	p, err := arg.NewParser(arg.Config{}, &args)
	if err != nil {
		log.Fatalf("there was an error in the definition of the Go struct: %v", err)
	}

	err = p.Parse(os.Args[1:])
	switch {
	case err == arg.ErrHelp: // found "--help" on command line
		p.WriteHelpForSubcommand(os.Stdout, p.SubcommandNames()...)
		os.Exit(0)
	case err == arg.ErrVersion: // found "--version" on command line
		fmt.Println(args.Version())
		os.Exit(0)
	case err != nil:
		fmt.Printf("error: %v\n", err)
		p.WriteUsageForSubcommand(os.Stdout, p.SubcommandNames()...)
		os.Exit(1)
	}

	switch {
	case args.Client != nil:
		tui.Run()
	case args.Server != nil:
		server.Run()
	default:
		log.Fatal("Command required")
	}

	// tui.Run()
}
