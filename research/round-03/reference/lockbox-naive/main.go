package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

func aead(pass string) cipher.AEAD {
	key := sha256.Sum256([]byte(pass))
	b, _ := aes.NewCipher(key[:])
	g, _ := cipher.NewGCM(b)
	return g
}

func load(path, pass string) map[string]string {
	m := map[string]string{}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return m
	}
	if err != nil {
		log.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	g := aead(pass)
	if err != nil || len(raw) < g.NonceSize() {
		log.Fatal("damaged file")
	}
	plain, err := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], nil)
	if err != nil {
		log.Fatal("wrong passphrase or damaged file")
	}
	json.Unmarshal(plain, &m)
	return m
}

func save(path, pass string, m map[string]string) {
	plain, _ := json.Marshal(m)
	g := aead(pass)
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	raw := g.Seal(nonce, nonce, plain, nil)
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(raw)), 0600); err != nil {
		log.Fatal(err)
	}
}

func main() {
	log.SetFlags(0)
	path := flag.String("file", "", "")
	flag.Parse()
	pass := os.Getenv("LOCKBOX_PASSPHRASE")
	if pass == "" {
		log.Fatal("LOCKBOX_PASSPHRASE is not set")
	}
	name := flag.Arg(1)
	switch flag.Arg(0) {
	case "set":
		if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(name) {
			log.Fatal("bad name")
		}
		v, _ := io.ReadAll(os.Stdin)
		m := load(*path, pass)
		m[name] = string(v)
		save(*path, pass, m)
	case "get":
		v, ok := load(*path, pass)[name]
		if !ok {
			log.Fatal("no such secret")
		}
		fmt.Print(v)
	case "list":
		var names []string
		for k := range load(*path, pass) {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Println(n)
		}
	case "rm":
		m := load(*path, pass)
		if _, ok := m[name]; !ok {
			log.Fatal("no such secret")
		}
		delete(m, name)
		save(*path, pass, m)
	case "run":
		args := flag.Args()[1:]
		if args[0] == "--" {
			args = args[1:]
		}
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.Env = os.Environ()
		for k, v := range load(*path, pass) {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		if err := cmd.Run(); err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				os.Exit(ee.ExitCode())
			}
			log.Fatal(err)
		}
	default:
		log.Fatal("usage: lockbox -file FILE set|get|list|rm|run")
	}
}
