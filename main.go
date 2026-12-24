package main

import (
	"embed"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"

	"kmlviewer/internal/server"
)

//go:embed internal/server/web/*
var webFS embed.FS

func main() {
	host := flag.String("host", "127.0.0.1", "host to listen on")
	port := flag.Int("port", 8080, "port to listen on (0 for random)")
	open := flag.Bool("open", true, "open the app in your default browser")
	file := flag.String("file", "", "KML file to load on startup (optional)")
	flag.Parse()

	addr := fmt.Sprintf("%s:%d", *host, *port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	actual := ln.Addr().String()
	url := fmt.Sprintf("http://%s/", actual)

	srv, err := server.New(webFS, *file)
	if err != nil {
		log.Fatalf("init server: %v", err)
	}

	log.Printf("KML Viewer running at %s", url)
	if *file != "" {
		log.Printf("Loaded file: %s", *file)
	}
	if *open {
		go openBrowser(url)
	}

	if err := http.Serve(ln, srv); err != nil {
		log.Fatalf("serve: %v", err)
	}
}

func openBrowser(url string) {
	// give server a moment
	time.Sleep(200 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
