// nextrefuel-core: o núcleo dos plugins do NextRefuel. Lê o uso das CLIs de IA nesta
// máquina e envia só os números (percentuais, renovações e, se a opção token_totals do
// plugin do Claude Code estiver ligada, totais de tokens por dia) ao celular.
//
//	nextrefuel-core hook <provedor>        chamado pelo gancho da CLI (lê o evento da entrada)
//	nextrefuel-core report --provider <p>  lê e envia agora (respeita o intervalo mínimo)
//	nextrefuel-core connect                mostra um código novo de conexão
//	nextrefuel-core show [provedor]        mostra exatamente o que seria enviado
//	nextrefuel-core status                 conexão e últimos envios
//	nextrefuel-core disconnect             tira este computador da conta
package main

import (
	"flag"
	"fmt"
	"os"

	"nextrefuel.dev/plugins/core/internal/run"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "hook":
		provider := "claude"
		if len(args) > 0 {
			provider = args[0]
		}
		run.Hook(provider, os.Stdin, os.Stdout)
		return // o gancho sempre sai com 0
	case "report":
		fs := flag.NewFlagSet("report", flag.ExitOnError)
		provider := fs.String("provider", "claude", "provedor")
		fs.String("source", "manual", "evento que disparou a leitura")
		force := fs.Bool("force", false, "ignora o intervalo mínimo")
		fs.Parse(args)
		if run.Inner() {
			return
		}
		err = run.Report(*provider, *force)
	case "connect":
		err = run.Connect(os.Stdout)
	case "phones":
		provider := "claude"
		if len(args) > 0 {
			provider = args[0]
		}
		err = run.Phones(provider, os.Stdout)
	case "init":
		provider := "claude"
		if len(args) > 0 {
			provider = args[0]
		}
		// "init claude novo": código para mais um celular, mesmo já conectado.
		err = run.Welcome(provider, len(args) > 1 && run.AnotherWord(args[1]), os.Stdout)
	case "show":
		provider := "claude"
		if len(args) > 0 {
			provider = args[0]
		}
		err = run.Show(provider, os.Stdout)
	case "status":
		err = run.Status(os.Stdout)
	case "disconnect":
		err = run.Disconnect(os.Stdout)
	case "version", "--version":
		fmt.Println(run.Version)
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "nextrefuel:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "uso: nextrefuel-core hook|report|connect|init|phones|show|status|disconnect|version")
	os.Exit(2)
}
