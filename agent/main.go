package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/kardianos/service"
)

func main() {
	var (
		configPath = flag.String("config", "", "path to config.json")
		svcCmd     = flag.String("service", "", "service control: install, uninstall, start, stop, restart")
		writeEx    = flag.String("write-example-config", "", "write an example config.json to this path and exit")
		presence   = flag.Bool("presence", false, "print console-user presence JSON and exit (used internally)")
		closeWin   = flag.String("close-windows", "", "post WM_CLOSE to these PIDs' windows and exit (used internally)")
	)
	flag.Parse()
	if *closeWin != "" {
		os.Exit(runCloseWindowsMode(*closeWin))
	}
	if *presence {
		os.Exit(runPresenceMode())
	}

	if *writeEx != "" {
		if err := writeExample(*writeEx); err != nil {
			log.Fatal(err)
		}
		fmt.Println("wrote", *writeEx)
		return
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}

	svcCfg := serviceConfig()
	prg := &agentService{cfg: cfg}
	s, err := service.New(prg, svcCfg)
	if err != nil {
		log.Fatal(err)
	}
	if *svcCmd != "" {
		if err := service.Control(s, *svcCmd); err != nil {
			log.Fatalf("service %s: %v", *svcCmd, err)
		}
		return
	}
	if err := s.Run(); err != nil {
		log.Fatal(err)
		os.Exit(1)
	}
}
