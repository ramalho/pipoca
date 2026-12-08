// Pipoca: a tiny chat for people on the same LAN.
package main

import (
	"flag"
	"log"
	"net"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	srv := NewServer(NewHub(historySize))

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	tcp := ln.Addr().(*net.TCPAddr)
	log.Printf("pipoca listening on %s", tcp)
	if tcp.IP.IsUnspecified() {
		for _, ip := range lanIPs() {
			log.Printf("  open http://%s:%d/", ip, tcp.Port)
		}
	}
	log.Fatal(http.Serve(ln, srv.Routes()))
}

// lanIPs returns the machine's non-loopback IPv4 addresses.
func lanIPs() []string {
	var ips []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			ips = append(ips, n.IP.String())
		}
	}
	return ips
}
