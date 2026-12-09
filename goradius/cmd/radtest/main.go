// Command radtest sends a single RADIUS Access-Request and prints the
// response. It's a dependency-free stand-in for the freeradius-utils
// radtest binary, using the same layeh.com/radius client library the
// goradius server itself is built on.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"layeh.com/radius"
	"layeh.com/radius/rfc2865"
)

func main() {
	server := flag.String("server", "127.0.0.1:1812", "RADIUS server address (host:port)")
	user := flag.String("user", "", "username")
	pass := flag.String("pass", "", "password")
	secret := flag.String("secret", "", "shared secret (must match the nas row for this client's source IP)")
	timeout := flag.Duration("timeout", 5*time.Second, "request timeout")
	flag.Parse()

	if *user == "" || *pass == "" || *secret == "" {
		fmt.Println("usage: radtest -user <username> -pass <password> -secret <shared-secret> [-server host:port] [-timeout 5s]")
		return
	}

	packet := radius.New(radius.CodeAccessRequest, []byte(*secret))
	if err := rfc2865.UserName_SetString(packet, *user); err != nil {
		log.Fatalf("set username: %v", err)
	}
	if err := rfc2865.UserPassword_SetString(packet, *pass); err != nil {
		log.Fatalf("set password: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	response, err := (&radius.Client{Retry: time.Second}).Exchange(ctx, packet, *server)
	if err != nil {
		log.Fatalf("exchange failed: %v", err)
	}

	fmt.Printf("response code: %s\n", response.Code)
	if ip := rfc2865.FramedIPAddress_Get(response); ip != nil {
		fmt.Printf("Framed-IP-Address: %s\n", ip)
	}
}
