package main

import (
	"net"
	"testing"
)

func TestListenWhenPortIsTaken(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	port := taken.Addr().(*net.TCPAddr).Port

	ln, err := listen(serverOptions{bind: "127.0.0.1", port: port})
	if err != nil {
		t.Fatalf("default port should fall back to a free one: %v", err)
	}
	defer ln.Close()
	if got := ln.Addr().(*net.TCPAddr).Port; got == port {
		t.Fatalf("got the taken port %d", got)
	}

	if ln, err := listen(serverOptions{bind: "127.0.0.1", port: port, portSet: true}); err == nil {
		ln.Close()
		t.Fatal("a port chosen by the user should not fall back")
	}
}
