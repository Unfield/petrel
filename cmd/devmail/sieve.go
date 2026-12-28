package main

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
)

// serveSieve is a ManageSieve server (RFC 5804) that keeps scripts without
// running them, so filters and vacation replies can be tried in Petrel.
func serveSieve(ln net.Listener) error {
	var mu sync.Mutex
	active := map[string]string{} // user → the active script's name
	for {
		c, err := ln.Accept()
		if err != nil {
			return err
		}
		go func() {
			defer c.Close()
			r := bufio.NewReader(c)
			user := ""
			say := func(s string) { io.WriteString(c, s+"\r\n") }
			say(`"IMPLEMENTATION" "devmail"`)
			say(`"SASL" "PLAIN"`)
			say(`"SIEVE" "fileinto reject envelope body imap4flags vacation date relational copy mailbox"`)
			say(`"VERSION" "1.0"`)
			say(`OK "ready"`)
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				line = strings.TrimRight(line, "\r\n")
				// A script comes as a literal after the line: {123+}
				if i := strings.LastIndexByte(line, '{'); i >= 0 && strings.HasSuffix(line, "+}") {
					n, err := strconv.Atoi(line[i+1 : len(line)-2])
					if err != nil || n > 1<<20 {
						return
					}
					if _, err := io.CopyN(io.Discard, r, int64(n)); err != nil {
						return
					}
					r.ReadString('\n')
				}
				word, rest, _ := strings.Cut(line, " ")
				word = strings.ToUpper(word)
				if word == "LOGOUT" {
					say(`OK "bye"`)
					return
				}
				if word == "AUTHENTICATE" {
					f := strings.Split(rest, `"`)
					raw, _ := base64.StdEncoding.DecodeString(f[max(0, len(f)-2)])
					p := strings.Split(string(raw), "\x00")
					if len(p) != 3 || p[2] != "petrel" {
						say(`NO "wrong password"`)
						continue
					}
					user = p[1]
					say(`OK "hello"`)
					continue
				}
				if user == "" {
					say(`NO "sign in first"`)
					continue
				}
				mu.Lock()
				switch word {
				case "LISTSCRIPTS":
					if active[user] != "" {
						say(fmt.Sprintf("%q ACTIVE", active[user]))
					}
				case "SETACTIVE":
					active[user] = strings.Trim(rest, `"`)
				}
				mu.Unlock()
				say(`OK "done"`)
			}
		}()
	}
}
